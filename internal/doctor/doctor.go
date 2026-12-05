// Package doctor checks whether this host and network can run WARP tunnels
// and explains what to change when they cannot.
package doctor

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/masque"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/scanner"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

// Level is the outcome of one check.
type Level int

const (
	OK Level = iota
	Warn
	Fail
	Skip
)

func (l Level) String() string {
	return [...]string{"OK", "WARN", "FAIL", "SKIP"}[l]
}

// MarshalText makes Level readable in JSON output.
func (l Level) MarshalText() ([]byte, error) { return []byte(strings.ToLower(l.String())), nil }

// Result is one line of the report.
type Result struct {
	Check  string `json:"check"`
	Level  Level  `json:"level"`
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

// Service is what the running pool reports about itself.
type Service struct {
	Healthy, Count int
	Transport      string
	Uptime         string
}

// Options say what to check and where. The zero value of a field means
// "skip" for the injectable functions and "use the default" otherwise.
type Options struct {
	Config     *config.Config
	ConfigPath string // "" = built-in defaults
	Store      *warp.Store
	Timeout    time.Duration // per network check (default 6s)

	NTPServer string // default time.cloudflare.com:123
	TimeURL   string // HTTP fallback for the clock check
	DNSNames  []string
	// LookupSystem / LookupBootstrap resolve with the host's resolver and
	// with public DNS servers.
	LookupSystem    func(ctx context.Context, host string) ([]netip.Addr, error)
	LookupBootstrap func(ctx context.Context, host string) ([]netip.Addr, error)
	WGEndpoints     []string // WireGuard endpoints to probe
	MasqueEndpoints []string // MASQUE endpoints to probe
	MasqueSNI       string
	API             *warp.Client
	APIHost         string
	ServiceStatus   func(ctx context.Context) (*Service, error)
	// BufferLimits reports the kernel's UDP buffer limits (default
	// netutil.UDPBufferLimits).
	BufferLimits func() (recv, send int, ok bool)
}

// Defaults used when an option is empty.
const (
	DefaultNTPServer = "time.cloudflare.com:123"
	DefaultTimeURL   = "http://www.cloudflare.com/cdn-cgi/trace"
)

// DefaultDNSNames are the names the WARP client needs.
var DefaultDNSNames = []string{"api.cloudflareclient.com", "engage.cloudflareclient.com"}

// Run performs all checks (the network ones in parallel) and returns the
// results in a fixed order.
func Run(ctx context.Context, o Options) []Result {
	if o.Timeout <= 0 {
		o.Timeout = 6 * time.Second
	}
	if o.NTPServer == "" {
		o.NTPServer = DefaultNTPServer
	}
	if o.TimeURL == "" {
		o.TimeURL = DefaultTimeURL
	}
	if len(o.DNSNames) == 0 {
		o.DNSNames = DefaultDNSNames
	}
	checks := []func(context.Context, Options) Result{
		checkConfig, checkAccounts, checkClock, checkDNS, checkWireGuard, checkMASQUE, checkUDPBuffers, checkAPI, checkService,
	}
	out := make([]Result, len(checks))
	var all sync.WaitGroup
	for i, c := range checks {
		all.Add(1)
		go func(i int, c func(context.Context, Options) Result) {
			defer all.Done()
			out[i] = c(ctx, o)
		}(i, c)
	}
	all.Wait()
	return out
}

// Failed reports whether any check failed.
func Failed(rs []Result) bool {
	for _, r := range rs {
		if r.Level == Fail {
			return true
		}
	}
	return false
}

func checkConfig(_ context.Context, o Options) Result {
	r := Result{Check: "config"}
	c := o.Config
	if c == nil {
		return Result{Check: "config", Level: Fail, Detail: "no configuration loaded"}
	}
	where := o.ConfigPath
	if where == "" {
		where = "built-in defaults"
	}
	r.Detail = fmt.Sprintf("%s: %d tunnels, transport %s", where, c.Count, c.Tunnel.Transport)
	if err := c.CheckExposure(); err != nil {
		r.Level = Fail
		r.Detail += "; " + strings.SplitN(err.Error(), "\n", 2)[0]
		r.Hint = "set auth.username/auth.password (and api.token), listen on 127.0.0.1, or set allow_open_proxy: true"
		return r
	}
	if open := c.OpenListeners(); len(open) > 0 {
		r.Level = Warn
		r.Detail += "; open without a password (allow_open_proxy): " + strings.Join(open, ", ")
	}
	return r
}

func checkAccounts(_ context.Context, o Options) Result {
	r := Result{Check: "accounts"}
	if o.Store == nil {
		r.Level, r.Detail = Skip, "no data directory yet"
		return r
	}
	active, bad := o.Store.Active(), o.Store.Invalid()
	masqueReady, canEnroll := 0, 0
	for _, a := range active {
		if a.MasqueReady() {
			masqueReady++
		} else if a.CanEnroll() {
			canEnroll++
		}
	}
	r.Detail = fmt.Sprintf("%d usable", len(active))
	if o.Config != nil {
		r.Detail += fmt.Sprintf(" (count is %d)", o.Config.Count)
	}
	if masqueReady > 0 {
		r.Detail += fmt.Sprintf(", %d enrolled for MASQUE", masqueReady)
	}
	if len(bad) > 0 {
		r.Level = Warn
		var parts []string
		for _, b := range bad {
			parts = append(parts, fmt.Sprintf("#%d %v", b.Index, b.Err))
		}
		r.Detail += fmt.Sprintf(", %d broken (skipped): %s", len(bad), strings.Join(parts, "; "))
		r.Hint = "fix or remove the broken entries in " + o.Store.Path() + " (lightwarp accounts shows them)"
	}
	if o.Config != nil && o.Config.Tunnel.Transport == config.TransportMASQUE && masqueReady+canEnroll < len(active) {
		r.Level = Warn
		r.Hint = "accounts imported from WireGuard files have no API token and cannot switch to MASQUE; they keep using WireGuard"
	}
	if len(active) == 0 {
		r.Detail = "none yet"
		if o.Config != nil && o.Config.Warp.AutoRegister {
			r.Detail += "; they are registered when the service starts"
		} else {
			r.Level = Warn
			r.Hint = "run lightwarp register -n 4, or set warp.auto_register: true"
		}
	}
	return r
}

// --- clock ---------------------------------------------------------------

func checkClock(ctx context.Context, o Options) Result {
	r := Result{Check: "clock"}
	nctx, ncancel := context.WithTimeout(ctx, o.Timeout/2)
	off, src, err := ntpOffset(nctx, o.NTPServer)
	ncancel()
	if err != nil {
		// UDP 123 may be blocked: fall back to an HTTP Date header.
		hctx, hcancel := context.WithTimeout(ctx, o.Timeout)
		defer hcancel()
		var herr error
		off, herr = httpDateOffset(hctx, o.TimeURL)
		if herr != nil {
			r.Level, r.Detail = Skip, fmt.Sprintf("could not get the time (NTP: %v; HTTP: %v)", err, herr)
			return r
		}
		src = "HTTP Date of " + o.TimeURL + ", 1s precision"
	}
	// off is "true time minus local time": positive means we are behind.
	abs, dir := off, "behind"
	if off < 0 {
		abs, dir = -off, "ahead"
	}
	r.Detail = fmt.Sprintf("%s %s (%s)", abs.Round(time.Millisecond), dir, src)
	if abs < time.Second {
		r.Detail = fmt.Sprintf("in sync, %s %s (%s)", abs.Round(time.Millisecond), dir, src)
	}
	switch {
	case abs > 5*time.Minute:
		r.Level = Fail
		r.Hint = "fix the system clock (e.g. enable NTP: timedatectl set-ntp true); TLS to the WARP API and HTTPS health checks fail with a wrong clock"
	case abs > 30*time.Second:
		r.Level = Warn
		r.Hint = "the clock drifts; enable NTP time sync"
	}
	return r
}

// ntpOffset asks an SNTP server (RFC 4330) how far the local clock is off.
func ntpOffset(ctx context.Context, server string) (time.Duration, string, error) {
	c, err := netutil.Dialer().DialContext(ctx, "udp", server)
	if err != nil {
		return 0, "", err
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	}
	req := make([]byte, 48)
	req[0] = 0x23 // version 4, client
	t1 := time.Now()
	if _, err := c.Write(req); err != nil {
		return 0, "", err
	}
	resp := make([]byte, 128)
	n, err := c.Read(resp)
	t4 := time.Now()
	if err != nil {
		return 0, "", err
	}
	if n < 48 || resp[0]&0x07 != 4 || resp[1] == 0 {
		return 0, "", errors.New("not an NTP server answer")
	}
	t2, t3 := ntpTime(resp[32:40]), ntpTime(resp[40:48])
	off := (t2.Sub(t1) + t3.Sub(t4)) / 2
	return off, "NTP " + server, nil
}

func ntpTime(b []byte) time.Time {
	sec := int64(binary.BigEndian.Uint32(b[:4])) - 2208988800 // 1900 -> 1970
	frac := int64(binary.BigEndian.Uint32(b[4:8]))
	return time.Unix(sec, frac*1e9>>32)
}

// httpDateOffset uses the Date header of a plain HTTP answer (works where
// UDP 123 is blocked; TLS is avoided because it needs a correct clock).
func httpDateOffset(ctx context.Context, url string) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return 0, err
	}
	hc := &http.Client{
		Transport:     &http.Transport{DialContext: netutil.Dialer().DialContext, Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer hc.CloseIdleConnections()
	t1 := time.Now()
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	rtt := time.Since(t1)
	date, err := http.ParseTime(resp.Header.Get("Date"))
	if err != nil {
		return 0, errors.New("no Date header")
	}
	local := t1.Add(rtt / 2).Truncate(time.Second)
	return date.Sub(local), nil
}

// --- DNS -----------------------------------------------------------------

// Iranian resolvers answer filtered names with addresses in 10.10.34.0/24.
var hijackNet = netip.MustParsePrefix("10.10.34.0/24")

func suspicious(ip netip.Addr) bool {
	return hijackNet.Contains(ip) || !ip.IsGlobalUnicast() || ip.IsPrivate()
}

func checkDNS(ctx context.Context, o Options) Result {
	r := Result{Check: "dns"}
	if o.LookupSystem == nil && o.LookupBootstrap == nil {
		r.Level, r.Detail = Skip, "no resolver configured"
		return r
	}
	var notes []string
	worst := OK
	raise := func(l Level) {
		if l > worst {
			worst = l
		}
	}
	for _, name := range o.DNSNames {
		var sys, boot []netip.Addr
		var sysErr, bootErr error
		if o.LookupSystem != nil {
			c, cancel := context.WithTimeout(ctx, o.Timeout)
			sys, sysErr = o.LookupSystem(c, name)
			cancel()
		}
		if o.LookupBootstrap != nil {
			c, cancel := context.WithTimeout(ctx, o.Timeout)
			boot, bootErr = o.LookupBootstrap(c, name)
			cancel()
		}
		var bad []string
		for _, ip := range sys {
			if suspicious(ip) {
				bad = append(bad, ip.String())
			}
		}
		switch {
		case len(bad) > 0:
			raise(Fail)
			notes = append(notes, fmt.Sprintf("%s -> %s from the system resolver (filtered/hijacked)", name, strings.Join(bad, ",")))
		case o.LookupSystem != nil && sysErr != nil && bootErr == nil && len(boot) > 0:
			raise(Warn)
			notes = append(notes, fmt.Sprintf("%s: system resolver failed (%v), public DNS works", name, shortErr(sysErr)))
		case (o.LookupSystem == nil || sysErr != nil) && (o.LookupBootstrap == nil || bootErr != nil):
			raise(Fail)
			notes = append(notes, fmt.Sprintf("%s: no resolver answered (%v)", name, shortErr(firstErr(sysErr, bootErr))))
		default:
			addrs := sys
			if len(addrs) == 0 {
				addrs = boot
			}
			notes = append(notes, fmt.Sprintf("%s -> %s", name, addrs[0]))
		}
	}
	r.Level, r.Detail = worst, strings.Join(notes, "; ")
	switch worst {
	case Fail:
		r.Hint = "LightWarp falls back to 1.1.1.1/8.8.8.8 itself, but a filtering resolver usually means the API is blocked too: set fixed tunnel.endpoints and import accounts, or register through another network"
	case Warn:
		r.Hint = "fix /etc/resolv.conf; LightWarp works around it with public DNS servers"
	}
	return r
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return errors.New("no answer")
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 90 {
		s = s[:90] + "..."
	}
	return s
}

// --- tunnels ----------------------------------------------------------------

func resolveAll(ctx context.Context, eps []string) []netip.AddrPort {
	var out []netip.AddrPort
	for _, e := range eps {
		if ap, err := netip.ParseAddrPort(e); err == nil {
			out = append(out, netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()))
			continue
		}
		host, port, err := net.SplitHostPort(e)
		if err != nil {
			continue
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err == nil && len(ips) > 0 {
			if ap, err := netip.ParseAddrPort(net.JoinHostPort(ips[0].Unmap().String(), port)); err == nil {
				out = append(out, ap)
			}
		}
	}
	return out
}

type probeResult struct {
	ep  netip.AddrPort
	rtt time.Duration
	err error
}

func summarize(rs []probeResult) (ok, bad []string) {
	sort.SliceStable(rs, func(i, j int) bool {
		if (rs[i].err == nil) != (rs[j].err == nil) {
			return rs[i].err == nil
		}
		return rs[i].rtt < rs[j].rtt
	})
	for _, r := range rs {
		if r.err == nil {
			ok = append(ok, fmt.Sprintf("%s (%s)", r.ep, r.rtt.Round(time.Millisecond)))
		} else {
			bad = append(bad, r.ep.String())
		}
	}
	return ok, bad
}

func checkWireGuard(ctx context.Context, o Options) Result {
	r := Result{Check: "udp/wireguard"}
	if o.Store == nil {
		r.Level, r.Detail = Skip, "needs a registered account (lightwarp register)"
		return r
	}
	var id *scanner.Identity
	for _, a := range o.Store.Active() {
		if a.OnMASQUE() {
			continue
		}
		res, ok := a.Reserved()
		id = &scanner.Identity{PrivateKey: a.PrivateKey, PeerKey: a.PeerKey, Reserved: res, UseReserved: ok}
		break
	}
	if id == nil {
		r.Level, r.Detail = Skip, "needs an account enrolled for WireGuard (lightwarp register)"
		return r
	}
	eps := resolveAll(ctx, o.WGEndpoints)
	if len(eps) == 0 {
		r.Level, r.Detail = Skip, "no WireGuard endpoints to probe"
		return r
	}
	rs := make([]probeResult, len(eps))
	var probes sync.WaitGroup
	for i, ep := range eps {
		probes.Add(1)
		go func(i int, ep netip.AddrPort) {
			defer probes.Done()
			var best time.Duration
			var err error
			for try := 0; try < 2; try++ { // UDP: one lost packet is no verdict
				var rtt time.Duration
				if rtt, err = scanner.Probe(ctx, *id, ep, o.Timeout/2, noiseOf(o)); err == nil {
					best = rtt
					break
				}
			}
			rs[i] = probeResult{ep: ep, rtt: best, err: err}
		}(i, ep)
	}
	probes.Wait()
	ok, bad := summarize(rs)
	if len(ok) == 0 {
		r.Level = Fail
		r.Detail = "no WireGuard handshake answer from " + strings.Join(bad, ", ")
		r.Hint = "UDP to WARP is blocked or throttled here: try tunnel.noise.count: 5, find working endpoints with lightwarp scan, or switch to tunnel.transport: masque"
		return r
	}
	r.Detail = "handshake answered by " + strings.Join(ok, ", ")
	if len(bad) > 0 {
		r.Level = Warn
		r.Detail += "; no answer from " + strings.Join(bad, ", ")
		r.Hint = "some endpoints/ports are blocked; LightWarp rotates to working ones, or pin them with tunnel.endpoints"
	}
	return r
}

func noiseOf(o Options) wg.NoiseConfig {
	if o.Config == nil {
		return wg.NoiseConfig{}
	}
	n := o.Config.Tunnel.Noise
	return wg.NoiseConfig{Count: n.Count, MinSize: n.MinSize, MaxSize: n.MaxSize, Delay: n.Delay}
}

func checkMASQUE(ctx context.Context, o Options) Result {
	r := Result{Check: "quic/masque"}
	eps := resolveAll(ctx, o.MasqueEndpoints)
	if len(eps) == 0 {
		r.Level, r.Detail = Skip, "no MASQUE endpoints to probe"
		return r
	}
	rs := make([]probeResult, len(eps))
	var probes sync.WaitGroup
	for i, ep := range eps {
		probes.Add(1)
		go func(i int, ep netip.AddrPort) {
			defer probes.Done()
			c, cancel := context.WithTimeout(ctx, o.Timeout)
			defer cancel()
			rtt, err := masque.Probe(c, ep, o.MasqueSNI)
			rs[i] = probeResult{ep: ep, rtt: rtt, err: err}
		}(i, ep)
	}
	probes.Wait()
	ok, bad := summarize(rs)
	masqueOn := o.Config != nil && o.Config.Tunnel.Transport == config.TransportMASQUE
	if len(ok) == 0 {
		r.Detail = "no QUIC answer from " + strings.Join(bad, ", ")
		r.Level = Warn
		if masqueOn {
			r.Level = Fail
		}
		r.Hint = "QUIC (UDP 443 and the other MASQUE ports) is blocked here; use tunnel.transport: wireguard"
		return r
	}
	r.Detail = "QUIC answered by " + strings.Join(ok, ", ")
	if len(bad) > 0 {
		r.Detail += "; no answer from " + strings.Join(bad, ", ")
	}
	if !masqueOn {
		r.Detail += " (MASQUE usable; transport is wireguard)"
	}
	return r
}

// --- API and service ----------------------------------------------------------

// checkUDPBuffers warns when the kernel keeps UDP socket buffers too small
// for bursts of tunnel packets: the drops make TCP inside the tunnel slow down.
func checkUDPBuffers(_ context.Context, o Options) Result {
	r := Result{Check: "udp buffers"}
	limits := o.BufferLimits
	if limits == nil {
		limits = netutil.UDPBufferLimits
	}
	recv, send, ok := limits()
	if !ok {
		r.Level, r.Detail = Skip, "the limits are not readable on this system"
		return r
	}
	r.Detail = fmt.Sprintf("net.core.rmem_max %s, wmem_max %s", bufSize(recv), bufSize(send))
	if min(recv, send) < netutil.UDPBufferLimit {
		r.Level = Warn
		r.Detail += fmt.Sprintf("; below %s, bursts of tunnel packets can be dropped and transfers slow down", bufSize(netutil.UDPBufferLimit))
		r.Hint = fmt.Sprintf("as root: sysctl -w net.core.rmem_max=%d net.core.wmem_max=%d (install.sh does this; for Docker, run it on the host)",
			netutil.UDPBufferLimit, netutil.UDPBufferLimit)
	}
	return r
}

func bufSize(n int) string {
	if n >= 1<<20 {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/(1<<20)), ".0") + " MiB"
	}
	return fmt.Sprintf("%d KiB", n>>10)
}

func checkAPI(ctx context.Context, o Options) Result {
	r := Result{Check: "warp api"}
	if o.API == nil {
		r.Level, r.Detail = Skip, "no API client"
		return r
	}
	c, cancel := context.WithTimeout(ctx, 2*o.Timeout)
	defer cancel()
	rtt, err := o.API.Ping(c)
	host := o.APIHost
	if host == "" {
		host = "the WARP API"
	}
	var apiErr *warp.APIError
	switch {
	case err == nil:
		r.Detail = fmt.Sprintf("%s answered in %s", host, rtt.Round(time.Millisecond))
	case errors.As(err, &apiErr):
		r.Level = Warn
		r.Detail = fmt.Sprintf("%s is reachable but answered HTTP %d", host, apiErr.Status)
	case errors.Is(err, warp.ErrRateLimited):
		r.Level = Warn
		r.Detail = fmt.Sprintf("%s is reachable but rate-limits this IP (HTTP 429)", host)
		r.Hint = "registration resumes after warp.rate_limit_wait"
	default:
		r.Level = Fail
		r.Detail = fmt.Sprintf("%s unreachable: %s", host, shortErr(err))
		r.Hint = "new accounts and MASQUE enrollment need the API; once one tunnel works LightWarp registers through it, otherwise import accounts made elsewhere (lightwarp import)"
		if strings.Contains(err.Error(), "TLS") || strings.Contains(err.Error(), "reset") {
			r.Hint = "the TLS connection is cut (SNI/DPI filtering); " + r.Hint
		}
	}
	return r
}

func checkService(ctx context.Context, o Options) Result {
	r := Result{Check: "service"}
	if o.ServiceStatus == nil {
		r.Level, r.Detail = Skip, "API disabled (api.listen is empty)"
		return r
	}
	c, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	st, err := o.ServiceStatus(c)
	if err != nil {
		r.Level, r.Detail = Skip, "not running ("+shortErr(err)+")"
		return r
	}
	r.Detail = fmt.Sprintf("running %s, %d/%d tunnels healthy, transport %s", st.Uptime, st.Healthy, st.Count, st.Transport)
	switch {
	case st.Healthy == 0 && st.Count > 0:
		r.Level = Fail
		r.Hint = "see lightwarp status and the logs (journalctl -u lightwarp)"
	case st.Healthy < st.Count:
		r.Level = Warn
		r.Hint = "see lightwarp status for the failing tunnels"
	}
	return r
}
