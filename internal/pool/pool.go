// Package pool runs N WARP tunnels in one process and exposes them as
// per-tunnel and shared (rotating) SOCKS5/HTTP proxies.
package pool

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/masque"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/proxy"
	"github.com/iprodev/LightWarp/internal/safe"
	"github.com/iprodev/LightWarp/internal/tun"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

// FallbackEndpoints are tried, in order, when a tunnel cannot reach its
// endpoint and no endpoint list is configured. They cover several WARP
// prefixes and the ports the official client uses.
var FallbackEndpoints = []string{
	"162.159.192.1:2408",
	"162.159.193.10:4500",
	"188.114.97.3:2408",
	"162.159.195.1:500",
	"188.114.96.10:1701",
	"162.159.192.10:854",
	"188.114.98.20:4500",
	"188.114.99.30:2408",
}

// FallbackEndpointsV6 are the IPv6 counterparts, tried first on hosts that
// have no IPv4 connectivity.
var FallbackEndpointsV6 = []string{
	"[2606:4700:d0::a29f:c001]:2408",
	"[2606:4700:d0::a29f:c005]:4500",
	"[2606:4700:d1::a29f:c001]:500",
	"[2606:4700:d1::a29f:c00a]:1701",
}

// MasqueHosts are the consumer MASQUE edge addresses, used next to the ones
// the API returns for an account, on every port in masque.Ports.
var (
	MasqueHosts   = []string{"162.159.198.1"}
	MasqueHostsV6 = []string{"2606:4700:103::1"}
)

// tunnel is one running WARP tunnel: WireGuard (*wg.Tunnel) or MASQUE
// (*masque.Tunnel).
type tunnel interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
	LookupHost(ctx context.Context, host string) ([]netip.Addr, error)
	ListenPacket(ipv6 bool) (net.PacketConn, error)
	Endpoint() netip.AddrPort
	SetEndpoint(netip.AddrPort) error
	Stats() wg.Stats
	Close()
}

// Pool owns the slots, their tunnels and the listeners.
type Pool struct {
	cfgp  atomic.Pointer[config.Config]
	store *warp.Store
	log   *slog.Logger
	guard *proxy.Guard

	slots []*Slot
	// WireGuard endpoints from tunnel.endpoints or the scanner.
	epMu      sync.RWMutex
	endpoints []netip.AddrPort
	// Which address families the host can reach the Internet with.
	hostV4, hostV6 bool

	rr        atomic.Uint64
	failovers atomic.Uint64
	vpn       atomic.Pointer[tun.Stack]
	uniqMu    sync.Mutex
	// budgetMu guards uniqueRegs, the registrations unique_ip made in the
	// last hour.
	budgetMu   sync.Mutex
	uniqueRegs []time.Time
	// failoverAfter bounds the first dial attempt on the rotating ports
	// when another tunnel could take over.
	failoverAfter time.Duration
	regMu         sync.Mutex
	rebuildMu     sync.Mutex
	warned        sync.Map // one-time warnings
	listeners     []net.Listener
	started       time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New prepares a pool. endpoints may be nil (scanner results or the
// configured list are passed here, already resolved).
func New(cfg *config.Config, store *warp.Store, endpoints []netip.AddrPort, log *slog.Logger) (*Pool, error) {
	if _, err := wg.ParseIPPreference(cfg.Tunnel.IPPreference); err != nil {
		return nil, err
	}
	p := &Pool{store: store, log: log, endpoints: endpoints}
	p.cfgp.Store(cfg)
	p.hostV4, p.hostV6 = netutil.HostFamilies()
	if !p.hostV4 && !p.hostV6 {
		p.hostV4 = true // unknown (no route yet): keep the IPv4 default
	}
	wg.SetMaxWorkers(cfg.Tunnel.Workers)
	p.guard = proxy.NewGuard(guardSettings(cfg))
	p.failoverAfter = 8 * time.Second
	for i := 1; i <= cfg.Count; i++ {
		s := &Slot{Index: i, state: StatePending}
		if cfg.SocksBasePort > 0 {
			s.SocksAddr = net.JoinHostPort(cfg.Listen, strconv.Itoa(cfg.SocksBasePort+i-1))
		}
		if cfg.HTTPBasePort > 0 {
			s.HTTPAddr = net.JoinHostPort(cfg.Listen, strconv.Itoa(cfg.HTTPBasePort+i-1))
		}
		if len(endpoints) > 1 {
			s.endpointIdx = i - 1 // spread tunnels over the configured/scanned endpoints
		}
		s.onSuspect = func() { p.suspect(s) }
		p.slots = append(p.slots, s)
	}
	return p, nil
}

func guardSettings(c *config.Config) proxy.Settings {
	return proxy.Settings{
		Auth:          proxy.Auth{Username: c.Auth.Username, Password: c.Auth.Password},
		IdleTimeout:   c.Proxy.IdleTimeout,
		MaxConns:      c.Proxy.MaxConns,
		MaxConnsPerIP: c.Proxy.MaxConnsPerIP,
		AuthFailures:  c.Auth.MaxFailures,
		BanTime:       c.Auth.BanTime,
	}
}

// conf is the current configuration (it changes on reload).
func (p *Pool) conf() *config.Config { return p.cfgp.Load() }

// Config returns the configuration the pool runs with.
func (p *Pool) Config() *config.Config { return p.conf() }

// Slots returns the slots (read-only use).
func (p *Pool) Slots() []*Slot { return p.slots }

// goSafe runs fn as a tracked background goroutine whose panic is logged
// instead of crashing the process.
func (p *Pool) goSafe(what string, fn func()) {
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		defer safe.Recover(p.log, what)
		fn()
	}()
}

// Start opens all listeners, starts tunnels for existing accounts and kicks
// off background registration and health checking.
func (p *Pool) Start(ctx context.Context) error {
	p.ctx, p.cancel = context.WithCancel(ctx)
	p.started = time.Now()
	cfg := p.conf()

	listen := func(addr string, srv interface{ Serve(net.Listener) error }) error {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		p.listeners = append(p.listeners, ln)
		p.goSafe("listener "+addr, func() { _ = srv.Serve(ln) })
		return nil
	}
	for _, s := range p.slots {
		pick := p.slotPicker(s)
		if s.SocksAddr != "" {
			if err := listen(s.SocksAddr, &proxy.SOCKS5{Pick: pick, Log: p.log, Guard: p.guard}); err != nil {
				p.Close()
				return fmt.Errorf("slot %d: %w", s.Index, err)
			}
		}
		if s.HTTPAddr != "" {
			if err := listen(s.HTTPAddr, &proxy.HTTP{Pick: pick, Log: p.log, Guard: p.guard}); err != nil {
				p.Close()
				return fmt.Errorf("slot %d: %w", s.Index, err)
			}
		}
	}
	if a := cfg.Pool.Socks; a != "" {
		if err := listen(a, &proxy.SOCKS5{Pick: p.poolPicker, Log: p.log, Guard: p.guard}); err != nil {
			p.Close()
			return fmt.Errorf("pool socks: %w", err)
		}
	}
	if a := cfg.Pool.HTTP; a != "" {
		if err := listen(a, &proxy.HTTP{Pick: p.poolPicker, Log: p.log, Guard: p.guard}); err != nil {
			p.Close()
			return fmt.Errorf("pool http: %w", err)
		}
	}

	for _, b := range p.store.Invalid() {
		p.log.Warn("skipping a broken entry in accounts.json", "entry", b.Index, "account", b.Short, "err", b.Err, "file", p.store.Path())
	}
	accounts := p.store.Active()
	var startWG sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, s := range p.slots {
		if i >= len(accounts) {
			break
		}
		startWG.Add(1)
		sem <- struct{}{}
		go func(s *Slot, a *warp.Account) {
			defer startWG.Done()
			defer func() { <-sem }()
			defer safe.Recover(p.log, "tunnel start")
			if err := p.startTunnel(s, a); err != nil {
				p.log.Error("tunnel failed to start", "slot", s.Index, "account", a.Short(), "err", err)
			}
		}(s, accounts[i])
	}
	startWG.Wait()

	if len(accounts) < len(p.slots) {
		if cfg.Warp.AutoRegister {
			p.goSafe("registration", p.registerMissing)
		} else {
			p.log.Warn("not enough accounts and auto_register is off", "have", len(accounts), "want", len(p.slots))
		}
	}
	p.goSafe("health loop", p.healthLoop)
	return nil
}

// Close stops everything.
func (p *Pool) Close() {
	if p.cancel != nil {
		p.cancel()
	}
	for _, ln := range p.listeners {
		_ = ln.Close()
	}
	for _, s := range p.slots {
		s.mu.Lock()
		t := s.tun
		s.tun = nil
		s.mu.Unlock()
		if t != nil {
			t.Close()
		}
	}
	p.wg.Wait()
}

// Guard returns the shared limits of the proxy front-ends.
func (p *Pool) Guard() *proxy.Guard { return p.guard }

// --- tunnels -----------------------------------------------------------------

// v6First reports whether IPv6 endpoints should be tried first: the host
// has IPv6 but no IPv4 connectivity.
func (p *Pool) v6First() bool { return p.hostV6 && !p.hostV4 }

// transportFor decides how the account's tunnel runs.
func (p *Pool) transportFor(a *warp.Account) string {
	wantMASQUE := p.conf().Tunnel.Transport == config.TransportMASQUE
	switch {
	case wantMASQUE && (a.MasqueReady() || a.CanEnroll()):
		return config.TransportMASQUE
	case wantMASQUE:
		p.warnOnce("nomasque:"+a.Short(), "account cannot use MASQUE (no API token, e.g. imported from a WireGuard file); using WireGuard", "account", a.Short())
		return config.TransportWireGuard
	case a.OnMASQUE() && !a.CanEnroll():
		p.warnOnce("onlymasque:"+a.Short(), "account is enrolled for MASQUE and has no API token to switch back; using MASQUE", "account", a.Short())
		return config.TransportMASQUE
	}
	return config.TransportWireGuard
}

func (p *Pool) warnOnce(key, msg string, args ...any) {
	if _, loaded := p.warned.LoadOrStore(key, true); !loaded {
		p.log.Warn(msg, args...)
	}
}

// prepare enrolls the device for the transport when it is not yet (one
// key per device at Cloudflare) and saves the result.
func (p *Pool) prepare(a *warp.Account, transport string) (*warp.Account, error) {
	var enroll func(*warp.Client, context.Context, *warp.Account) error
	what := ""
	switch {
	case transport == config.TransportMASQUE && !a.MasqueReady():
		enroll, what = (*warp.Client).EnrollMASQUE, "MASQUE"
	case transport == config.TransportWireGuard && a.OnMASQUE():
		enroll, what = (*warp.Client).EnrollWireGuard, "WireGuard"
	default:
		return a, nil
	}
	// One API call at a time, like registrations: switching a large pool
	// must not burst the API into rate limiting.
	p.regMu.Lock()
	defer p.regMu.Unlock()
	upd := *a
	err := p.apiCall(p.ctx, func(c *warp.Client) error {
		ctx, cancel := context.WithTimeout(p.ctx, 45*time.Second)
		defer cancel()
		u := *a
		if err := enroll(c, ctx, &u); err != nil {
			return err
		}
		upd = u
		return nil
	})
	if err != nil {
		return a, fmt.Errorf("switch account to %s: %w", what, err)
	}
	if err := p.store.Update(&upd); err != nil {
		p.log.Error("cannot save account", "err", err)
	}
	p.log.Info("account switched to "+what, "account", upd.Short())
	return &upd, nil
}

func (p *Pool) candidateEndpoints(a *warp.Account, transport string) []string {
	if transport == config.TransportMASQUE {
		return p.masqueEndpoints(a)
	}
	p.epMu.RLock()
	eps := p.endpoints
	p.epMu.RUnlock()
	if len(eps) > 0 {
		out := make([]string, len(eps))
		for i, e := range eps {
			out[i] = e.String()
		}
		return out
	}
	var v4, v6 []string
	if a != nil {
		if a.Endpoint != "" {
			v4 = append(v4, a.Endpoint)
		}
		if a.EndpointV6 != "" {
			v6 = append(v6, a.EndpointV6)
		}
	}
	v4 = append(v4, FallbackEndpoints...)
	v6 = append(v6, FallbackEndpointsV6...)
	return p.ordered(v4, v6)
}

// masqueEndpoints lists tunnel.masque.endpoints, or the account's and the
// default MASQUE hosts on every MASQUE port.
func (p *Pool) masqueEndpoints(a *warp.Account) []string {
	if eps := p.conf().Tunnel.Masque.Endpoints; len(eps) > 0 {
		return append([]string(nil), eps...)
	}
	h4, h6 := MasqueHosts, MasqueHostsV6
	if a != nil && a.MasqueEndpoint != "" {
		h4 = append([]string{a.MasqueEndpoint}, h4...)
	}
	if a != nil && a.MasqueEndpointV6 != "" {
		h6 = append([]string{a.MasqueEndpointV6}, h6...)
	}
	var v4, v6 []string
	for _, port := range masque.Ports {
		ps := strconv.Itoa(int(port))
		for _, h := range h4 {
			v4 = append(v4, net.JoinHostPort(h, ps))
		}
		for _, h := range h6 {
			v6 = append(v6, net.JoinHostPort(h, ps))
		}
	}
	return p.ordered(v4, v6)
}

// ordered joins the families (IPv6 first on IPv6-only hosts) and drops
// duplicates.
func (p *Pool) ordered(v4, v6 []string) []string {
	all := append(v4, v6...)
	if p.v6First() {
		all = append(v6, v4...)
	}
	out := make([]string, 0, len(all))
	seen := map[string]bool{}
	for _, e := range all {
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}

// resolveEndpoints returns up to max endpoints starting at the slot's
// current index.
func (p *Pool) resolveEndpoints(s *Slot, a *warp.Account, transport string, max int) ([]netip.AddrPort, error) {
	cands := p.candidateEndpoints(a, transport)
	s.mu.RLock()
	idx := s.endpointIdx
	s.mu.RUnlock()
	ctx, cancel := context.WithTimeout(p.ctx, 10*time.Second)
	defer cancel()
	var out []netip.AddrPort
	var lastErr error = errors.New("no endpoint")
	for i := 0; i < len(cands) && len(out) < max; i++ {
		ep, err := netutil.ResolveAddrPort(ctx, cands[(idx+i)%len(cands)], p.v6First())
		if err != nil {
			lastErr = err
			continue
		}
		out = append(out, ep)
	}
	if len(out) == 0 {
		return nil, lastErr
	}
	return out, nil
}

func (p *Pool) stackOptions(cfg *config.Config) wg.StackOptions {
	pref, _ := wg.ParseIPPreference(cfg.Tunnel.IPPreference)
	var dns []netip.Addr
	for _, d := range cfg.Tunnel.DNS {
		if ip, err := netip.ParseAddr(d); err == nil {
			dns = append(dns, ip)
		}
	}
	return wg.StackOptions{MTU: cfg.Tunnel.MTU, TCPBufferMax: int(cfg.Tunnel.TCPBufferMax), DNS: dns, Preference: pref}
}

func (p *Pool) tunnelConfig(a *warp.Account, ep netip.AddrPort) (wg.TunnelConfig, error) {
	cfg := p.conf()
	addrs, err := a.Addresses()
	if err != nil {
		return wg.TunnelConfig{}, err
	}
	res, ok := a.Reserved()
	n := cfg.Tunnel.Noise
	return wg.TunnelConfig{
		PrivateKey:  a.PrivateKey,
		PeerKey:     a.PeerKey,
		Addresses:   addrs,
		Endpoint:    ep,
		Reserved:    res,
		UseReserved: ok && cfg.Tunnel.Reserved,
		Keepalive:   cfg.Tunnel.Keepalive,
		Noise:       wg.NoiseConfig{Count: n.Count, MinSize: n.MinSize, MaxSize: n.MaxSize, Delay: n.Delay},
		Stack:       p.stackOptions(cfg),
		Logger:      p.log.With("slot-account", a.Short()),
	}, nil
}

// masqueConnectTimeout bounds one MASQUE connection attempt.
var masqueConnectTimeout = 10 * time.Second

func (p *Pool) buildTunnel(a *warp.Account, ep netip.AddrPort, transport string) (tunnel, error) {
	if transport != config.TransportMASQUE {
		tc, err := p.tunnelConfig(a, ep)
		if err != nil {
			return nil, err
		}
		t, err := wg.Start(tc)
		if err != nil {
			return nil, err
		}
		return t, nil
	}
	cfg := p.conf()
	priv, err := a.MasquePrivateKey()
	if err != nil {
		return nil, err
	}
	peer, err := a.MasquePeerPublicKey()
	if err != nil {
		return nil, err
	}
	addrs, err := a.Addresses()
	if err != nil {
		return nil, err
	}
	t, err := masque.Start(masque.Config{
		PrivateKey: priv, PeerKey: peer, Addresses: addrs, Endpoint: ep,
		SNI: cfg.Tunnel.Masque.SNI, Keepalive: cfg.Tunnel.Keepalive,
		Stack: p.stackOptions(cfg), Logger: p.log.With("slot-account", a.Short()),
		ConnectTimeout: masqueConnectTimeout,
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// startTunnel (re)builds the tunnel of a slot with account a.
func (p *Pool) startTunnel(s *Slot, a *warp.Account) error {
	s.mu.Lock()
	old := s.tun
	s.tun, s.acct, s.state = nil, a, StateStarting
	s.healthy, s.checked, s.fails = false, false, 0
	s.mu.Unlock()
	if old != nil {
		old.Close()
	}

	transport := p.transportFor(a)
	err := p.ctx.Err()
	if err == nil {
		a, err = p.prepare(a, transport)
	}
	if err == nil {
		s.mu.Lock()
		s.acct = a
		s.mu.Unlock()
		// WireGuard tunnels start without contacting the endpoint; a MASQUE
		// tunnel connects first, so try a few endpoints right away.
		tries := 1
		if transport == config.TransportMASQUE {
			tries = 3
		}
		var eps []netip.AddrPort
		if eps, err = p.resolveEndpoints(s, a, transport, tries); err == nil {
			for i, ep := range eps {
				var t tunnel
				if t, err = p.buildTunnel(a, ep, transport); err != nil {
					if p.ctx.Err() != nil {
						return p.ctx.Err()
					}
					p.log.Debug("tunnel could not connect", "slot", s.Index, "endpoint", ep, "err", err)
					continue
				}
				s.mu.Lock()
				if p.ctx.Err() != nil {
					s.mu.Unlock()
					t.Close()
					return p.ctx.Err()
				}
				s.tun, s.state, s.lastErr, s.transport = t, StateUp, "", transport
				s.endpointIdx += i
				s.mu.Unlock()
				p.log.Info("tunnel up", "slot", s.Index, "account", a.Short(), "transport", transport, "endpoint", ep, "socks", s.SocksAddr)
				p.goSafe("health check", func() {
					select {
					case <-time.After(1500 * time.Millisecond):
						p.checkSlot(s)
					case <-p.ctx.Done():
					}
				})
				return nil
			}
			if len(eps) > 1 {
				s.mu.Lock()
				s.endpointIdx += len(eps) - 1 // restartDown continues after these
				s.mu.Unlock()
			}
		}
	}
	s.mu.Lock()
	s.state, s.lastErr = StateDown, err.Error()
	s.mu.Unlock()
	return err
}

// --- registration --------------------------------------------------------------

// apiCall runs fn against the WARP API directly and, when that fails, once
// more through a healthy tunnel (the API may be filtered or rate-limited on
// the host network).
func (p *Pool) apiCall(ctx context.Context, fn func(*warp.Client) error) error {
	err := fn(warp.NewClient(nil))
	if err == nil || errors.Is(err, warp.ErrRateLimited) || ctx.Err() != nil {
		return err
	}
	for _, s := range p.slots {
		if s.Healthy() {
			p.log.Debug("WARP API call failed directly, retrying through a tunnel", "slot", s.Index, "err", err)
			if err2 := fn(warp.NewClient(s.DialContext)); err2 == nil {
				return nil
			}
			break
		}
	}
	return err
}

// register creates a new account.
func (p *Pool) register(ctx context.Context) (*warp.Account, error) {
	return p.registerWith(ctx, p.conf().Warp.License)
}

// RegisterAccount creates a WARP account, directly or through a healthy
// tunnel when the API is blocked, applies license (warp.license when
// empty) and stores it; the pool uses it as a spare.
func (p *Pool) RegisterAccount(ctx context.Context, license string) (*warp.Account, error) {
	if license == "" {
		license = p.conf().Warp.License
	}
	a, err := p.registerWith(ctx, license)
	if err != nil {
		return nil, err
	}
	return a, p.store.Add(a)
}

// WarpAPI calls the WARP API directly, or through a healthy tunnel when the
// direct call fails.
func (p *Pool) WarpAPI(ctx context.Context, fn func(*warp.Client) error) error {
	return p.apiCall(ctx, fn)
}

func (p *Pool) registerWith(ctx context.Context, license string) (*warp.Account, error) {
	p.regMu.Lock()
	defer p.regMu.Unlock()
	var acc *warp.Account
	err := p.apiCall(ctx, func(c *warp.Client) error {
		rctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		a, err := c.Register(rctx)
		if err != nil {
			return err
		}
		if lic := license; lic != "" {
			if err := c.ApplyLicense(rctx, a, lic); err != nil {
				p.log.Warn("could not apply WARP+ license", "account", a.Short(), "err", err)
			}
		}
		acc = a
		return nil
	})
	return acc, err
}

// spare returns a stored, unused, usable account if there is one.
func (p *Pool) spare() *warp.Account {
	inUse := map[warp.Key]bool{}
	for _, s := range p.slots {
		if a := s.account(); a != nil {
			inUse[a.PrivateKey] = true
		}
	}
	for _, a := range p.store.Active() {
		if !inUse[a.PrivateKey] {
			return a
		}
	}
	return nil
}

func (p *Pool) sleep(d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-p.ctx.Done():
		return false
	}
}

func (p *Pool) registerMissing() {
	backoff := 15 * time.Second
	for _, s := range p.slots {
		if s.account() != nil {
			continue
		}
		for p.ctx.Err() == nil {
			a := p.spare()
			if a == nil {
				var err error
				a, err = p.register(p.ctx)
				if errors.Is(err, warp.ErrRateLimited) {
					wait := p.conf().Warp.RateLimitWait
					p.log.Warn("Cloudflare rate limit hit, waiting before the next registration", "wait", wait)
					if !p.sleep(wait) {
						return
					}
					continue
				}
				if err != nil {
					p.log.Warn("registration failed", "slot", s.Index, "err", err, "retry_in", backoff)
					if !p.sleep(backoff) {
						return
					}
					if backoff *= 2; backoff > 5*time.Minute {
						backoff = 5 * time.Minute
					}
					continue
				}
				if err := p.store.Add(a); err != nil {
					p.log.Error("cannot save account", "err", err)
				}
				p.log.Info("registered WARP account", "slot", s.Index, "account", a.Short(), "type", a.AccountType)
			}
			backoff = 15 * time.Second
			if err := p.startTunnel(s, a); err != nil {
				p.log.Error("tunnel failed to start", "slot", s.Index, "err", err)
			}
			break
		}
		if !p.sleep(p.conf().Warp.RegisterDelay) {
			return
		}
	}
}

// --- picking -------------------------------------------------------------------

// Picker returns the rotating pool's picker, for front-ends outside this
// package (the TUN device of the app's VPN).
func (p *Pool) Picker() proxy.Picker { return p.poolPicker }

// IdleTimeout is the current proxy.idle_timeout.
func (p *Pool) IdleTimeout() time.Duration { return p.guard.Settings().IdleTimeout }

// SetVPN reports a running TUN device in Status.
func (p *Pool) SetVPN(t *tun.Stack) { p.vpn.Store(t) }

// ClearVPN removes t from Status unless another device replaced it.
func (p *Pool) ClearVPN(t *tun.Stack) { p.vpn.CompareAndSwap(t, nil) }

func (p *Pool) slotPicker(s *Slot) proxy.Picker {
	return func(net.Addr) (proxy.Dialer, func(), error) {
		if !s.usable() {
			return nil, nil, proxy.ErrNoEgress
		}
		return s, s.acquire(), nil
	}
}

func (p *Pool) poolPicker(client net.Addr) (proxy.Dialer, func(), error) {
	s := p.pick(client, nil)
	if s == nil {
		return nil, nil, proxy.ErrNoEgress
	}
	d := &poolDialer{p: p, client: client, cur: s, rel: s.acquire(), tried: []*Slot{s}}
	return d, d.release, nil
}

// suspect runs a health check right away after repeated dial failures.
func (p *Pool) suspect(s *Slot) {
	if p.ctx == nil || p.ctx.Err() != nil {
		return
	}
	p.log.Debug("repeated dial failures, checking tunnel now", "slot", s.Index)
	p.goSafe("health check", func() { p.checkSlot(s) })
}

// poolDialer serves one client of a rotating port. When a dial fails in a
// way that points at the tunnel, it moves the client to another tunnel
// instead of returning the error.
type poolDialer struct {
	p      *Pool
	client net.Addr
	mu     sync.Mutex
	cur    *Slot
	rel    func()
	tried  []*Slot
}

const maxDialAttempts = 3

func (d *poolDialer) slot() *Slot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cur
}

func (d *poolDialer) release() {
	d.mu.Lock()
	r := d.rel
	d.rel = nil
	d.mu.Unlock()
	if r != nil {
		r()
	}
}

func (d *poolDialer) switchSlot() *Slot {
	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.p.pick(d.client, d.tried)
	if next == nil {
		return nil
	}
	if d.rel != nil {
		d.rel()
	}
	d.cur, d.rel = next, next.acquire()
	d.tried = append(d.tried, next)
	d.p.failovers.Add(1)
	return next
}

func (d *poolDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var lastErr error
	for attempt := 0; attempt < maxDialAttempts; attempt++ {
		s := d.slot()
		if attempt > 0 {
			if s = d.switchSlot(); s == nil {
				break
			}
			d.p.log.Debug("failing over", "to_slot", s.Index, "target", address, "err", lastErr)
		}
		actx, cancel := ctx, context.CancelFunc(func() {})
		d.mu.Lock()
		alternative := len(d.p.candidates(d.tried)) > 0
		d.mu.Unlock()
		if alternative && d.p.failoverAfter > 0 {
			actx, cancel = context.WithTimeout(ctx, d.p.failoverAfter)
		}
		c, err := s.DialContext(actx, network, address)
		cancel()
		if err == nil {
			// The client stays on this tunnel; earlier failures are
			// forgotten so a long keep-alive session can fail over again.
			d.mu.Lock()
			d.tried = d.tried[:0]
			d.tried = append(d.tried, s)
			d.mu.Unlock()
			return c, nil
		}
		lastErr = err
		if ctx.Err() != nil || !tunnelSuspect(err) {
			return nil, err
		}
	}
	return nil, lastErr
}

func (d *poolDialer) LookupHost(ctx context.Context, host string) ([]netip.Addr, error) {
	return d.slot().LookupHost(ctx, host)
}

func (d *poolDialer) ListenPacket(v6 bool) (net.PacketConn, error) {
	return d.slot().ListenPacket(v6)
}

// candidates returns the healthy slots (or, if none is verified yet, the
// running ones), leaving out exclude.
func (p *Pool) candidates(exclude []*Slot) []*Slot {
	skip := func(s *Slot) bool {
		for _, e := range exclude {
			if e == s {
				return true
			}
		}
		return false
	}
	var healthy, usable []*Slot
	for _, s := range p.slots {
		if skip(s) {
			continue
		}
		if s.Healthy() {
			healthy = append(healthy, s)
		} else if s.usable() {
			usable = append(usable, s)
		}
	}
	if len(healthy) > 0 {
		return healthy
	}
	return usable
}

func (p *Pool) pick(client net.Addr, exclude []*Slot) *Slot {
	cands := p.candidates(exclude)
	if len(cands) == 0 {
		return nil
	}
	switch p.conf().Pool.Strategy {
	case "random":
		return cands[rand.IntN(len(cands))]
	case "least_conn":
		best := cands[0]
		for _, s := range cands[1:] {
			if s.active.Load() < best.active.Load() {
				best = s
			}
		}
		return best
	case "sticky":
		h := fnv.New32a()
		if ta, ok := client.(*net.TCPAddr); ok {
			h.Write(ta.IP)
		} else if client != nil {
			h.Write([]byte(client.String()))
		}
		// Hash over all slots so the mapping survives unrelated failures,
		// then walk to the next candidate.
		start := int(h.Sum32() % uint32(len(p.slots)))
		ok := map[*Slot]bool{}
		for _, s := range cands {
			ok[s] = true
		}
		for i := 0; i < len(p.slots); i++ {
			if s := p.slots[(start+i)%len(p.slots)]; ok[s] {
				return s
			}
		}
		return cands[0]
	default:
		// Modulo in uint64: converting the counter to int first goes
		// negative on 32-bit CPUs after 2^31 connections and panics.
		return cands[(p.rr.Add(1)-1)%uint64(len(cands))]
	}
}
