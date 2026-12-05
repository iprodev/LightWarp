package main

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/pool"
)

type apiClient struct {
	base  string
	token string
	hc    *http.Client
	tls   bool   // api.tls: HTTPS with a self-signed certificate
	pin   string // its SHA-256 fingerprint; "" when the data directory is not readable
}

func newAPIClient(args []string, name string, extra ...func(*flag.FlagSet)) (*apiClient, []string, error) {
	fs, cfgPath := flagSet(name)
	addr := fs.String("api", "", "API address (default: api.listen from the config)")
	token := fs.String("token", "", "API token (default: api.token from the config)")
	for _, f := range extra {
		f(fs)
	}
	pos := parse(fs, args)
	cfg, err := loadConfig(*cfgPath)
	if errors.Is(err, os.ErrPermission) {
		// /etc/lightwarp/config.yaml is readable by root and the service
		// only; fall back to the default API address.
		fmt.Fprintln(os.Stderr, "note: config not readable, using the default API address (use sudo if a token is set)")
		cfg, err = config.Load("")
	}
	if err != nil {
		return nil, nil, err
	}
	a := apiClientFor(cfg)
	if *addr != "" {
		a.base = *addr
	}
	if *token != "" {
		a.token = *token
	}
	if a.base == "" {
		return nil, nil, errors.New("api.listen is empty; enable the API to use this command")
	}
	a.base = a.url(a.base)
	if err := a.secure(); err != nil {
		return nil, nil, err
	}
	return a, pos, nil
}

// apiClientFor talks to the API configured in cfg.
func apiClientFor(cfg *config.Config) *apiClient {
	c := &apiClient{base: cfg.API.Listen, token: cfg.API.Token, hc: &http.Client{Timeout: 2 * time.Minute}, tls: cfg.API.TLS}
	if c.tls {
		c.pin, _ = api.CertFingerprint(cfg.DataDir)
	}
	return c
}

// url turns api.listen into the URL to call.
func (a *apiClient) url(listen string) string {
	u := apiURL(listen)
	if a.tls && strings.HasPrefix(u, "http://") && !strings.Contains(listen, "://") {
		u = "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}

// secure pins the API certificate for https URLs. Without the fingerprint
// (the data directory is not readable) only loopback is accepted.
func (a *apiClient) secure() error {
	if !strings.HasPrefix(a.base, "https://") {
		return nil
	}
	u, err := url.Parse(a.base)
	if err != nil {
		return err
	}
	if a.pin == "" {
		if ip := net.ParseIP(u.Hostname()); !(u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()) {
			return errors.New("cannot check the API certificate: the data directory is not readable (use sudo)")
		}
	}
	pin := a.pin
	a.hc.Transport = &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // self-signed; pinned below
		VerifyConnection: func(cs tls.ConnectionState) error {
			if pin == "" || len(cs.PeerCertificates) > 0 && api.Fingerprint(cs.PeerCertificates[0].Raw) == pin {
				return nil
			}
			return errors.New("the API certificate does not match " + api.CertFile)
		},
	}}
	return nil
}

// apiURL turns api.listen into a URL; 0.0.0.0/:: (Docker) is reached on
// loopback.
func apiURL(listen string) string {
	if strings.Contains(listen, "://") {
		return listen
	}
	if host, port, err := net.SplitHostPort(listen); err == nil {
		if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
			if ip != nil && ip.To4() == nil {
				host = "::1"
			} else {
				host = "127.0.0.1"
			}
			listen = net.JoinHostPort(host, port)
		}
	}
	return "http://" + listen
}

func (a *apiClient) do(method, path string, out any) error {
	req, err := http.NewRequest(method, a.base+path, nil)
	if err != nil {
		return err
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, err := a.hc.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach LightWarp at %s (is it running?): %w", a.base, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct{ Error string }
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("API: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if w, ok := out.(io.Writer); ok {
		_, err = w.Write(body)
		return err
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func printStatus(st pool.Status) {
	fmt.Printf("LightWarp %s  up %s  tunnels %d/%d healthy  RAM %s (heap %s)  goroutines %d\n",
		st.Version, st.Uptime, st.Healthy, st.Count, humanBytes(st.RSSBytes), humanBytes(st.HeapBytes), st.Goroutines)
	if st.PoolSocks != "" || st.PoolHTTP != "" {
		fmt.Printf("rotating pool: socks5=%s http=%s strategy=%s failovers=%d\n", dash(st.PoolSocks), dash(st.PoolHTTP), st.Strategy, st.Failovers)
	}
	fmt.Printf("transport: %s   clients: %d open, %d refused by limits, %d from banned addresses\n",
		dash(st.Transport), st.Clients, st.Rejected, st.Banned)
	mode := "off"
	if st.UniqueMode {
		mode = "on"
	}
	fmt.Printf("exit IPs: %d unique of %d healthy tunnels (unique_ip %s)\n", st.UniqueIPs, st.Healthy, mode)
	fmt.Println()
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tSOCKS5\tSTATE\tHEALTH\tEXIT IP\tCOLO\tLATENCY\tVIA\tENDPOINT\tCONNS\tRX/TX\tACCOUNT")
	for _, s := range st.Slots {
		health := "unknown"
		switch {
		case s.Healthy:
			health = "ok"
		case s.Checked:
			health = fmt.Sprintf("fail(%d)", s.Fails)
		}
		lat := "-"
		if s.LatencyMs > 0 {
			lat = fmt.Sprintf("%dms", s.LatencyMs)
		}
		via := "-"
		switch s.Transport {
		case "wireguard":
			via = "wg"
		case "masque":
			via = "masque"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d/%d\t%s/%s\t%s\n",
			s.Index, dash(s.Socks), s.State, health, exitIP(s), dash(s.Colo), lat, via, dash(s.Endpoint),
			s.ActiveConns, s.TotalConns, humanBytes(s.RxBytes), humanBytes(s.TxBytes), dash(s.Account))
	}
	tw.Flush()
	for _, s := range st.Slots {
		if s.Error != "" && !s.Healthy {
			fmt.Printf("  #%d: %s\n", s.Index, s.Error)
		}
	}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// healthOpts are shared by status and test.
type healthOpts struct {
	quiet      bool
	minHealthy int
}

func (o *healthOpts) flags(fs *flag.FlagSet) {
	fs.BoolVar(&o.quiet, "q", false, "print nothing unless unhealthy (for Docker/cron healthchecks)")
	fs.BoolVar(&o.quiet, "quiet", false, "same as -q")
	fs.IntVar(&o.minHealthy, "min-healthy", 0, "healthy tunnels required for exit code 0 (0 = all)")
}

// verdict turns a status into the exit code: 0 when enough tunnels are
// healthy, 1 otherwise (Docker treats 1 as unhealthy; 2 is reserved).
func verdict(st pool.Status, o healthOpts) error {
	need := st.Count
	if o.minHealthy > 0 && o.minHealthy < need {
		need = o.minHealthy
	}
	if st.Healthy >= need && need > 0 {
		return nil
	}
	var bad []string
	for _, s := range st.Slots {
		if !s.Healthy {
			bad = append(bad, "#"+strconv.Itoa(s.Index))
		}
	}
	return &exitStatus{code: 1, msg: fmt.Sprintf("unhealthy: %d of %d tunnels healthy, %d required (not healthy: %s)",
		st.Healthy, st.Count, need, strings.Join(bad, " "))}
}

func cmdStatus(args []string) error {
	var o healthOpts
	c, _, err := newAPIClient(args, "status", o.flags)
	if err != nil {
		return err
	}
	var st pool.Status
	if err := c.do(http.MethodGet, "/api/status", &st); err != nil {
		return err
	}
	if !o.quiet {
		printStatus(st)
	}
	return verdict(st, o)
}

func cmdTest(args []string) error {
	var o healthOpts
	c, _, err := newAPIClient(args, "test", o.flags)
	if err != nil {
		return err
	}
	if !o.quiet {
		fmt.Fprintln(os.Stderr, "checking every tunnel...")
	}
	var st pool.Status
	if err := c.do(http.MethodPost, "/api/check", &st); err != nil {
		return err
	}
	if !o.quiet {
		printStatus(st)
	}
	return verdict(st, o)
}

func cmdExport(args []string) error {
	var host string
	var healthy bool
	c, pos, err := newAPIClient(args, "export", func(fs *flag.FlagSet) {
		fs.StringVar(&host, "host", "", "host/IP to put into URLs of proxies listening on 0.0.0.0")
		fs.BoolVar(&healthy, "healthy", false, "only list healthy tunnels")
	})
	if err != nil {
		return err
	}
	format := "list"
	if len(pos) > 0 {
		format = pos[0]
	}
	if format != "list" && format != "json" {
		return errors.New("usage: lightwarp export [list|json] [--host IP] [--healthy]")
	}
	q := url.Values{"format": {format}}
	if host != "" {
		q.Set("host", host)
	}
	if healthy {
		q.Set("healthy", "1")
	}
	return c.do(http.MethodGet, "/api/export?"+q.Encode(), os.Stdout)
}

func cmdSlotAction(action string, args []string) error {
	c, pos, err := newAPIClient(args, action)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: lightwarp %s N", action)
	}
	var ss pool.SlotStatus
	if err := c.do(http.MethodPost, "/api/slots/"+pos[0]+"/"+action, &ss); err != nil {
		return err
	}
	fmt.Printf("tunnel %d: state=%s endpoint=%s account=%s\n", ss.Index, ss.State, dash(ss.Endpoint), dash(ss.Account))
	return nil
}

func cmdReload(args []string) error {
	c, _, err := newAPIClient(args, "reload")
	if err != nil {
		return err
	}
	var res api.ReloadResult
	if err := c.do(http.MethodPost, "/api/reload", &res); err != nil {
		return fmt.Errorf("reload: %w", err)
	}
	if len(res.Changed) == 0 {
		fmt.Println("configuration reloaded; nothing changed")
	} else {
		fmt.Println("configuration reloaded; applied:", strings.Join(res.Changed, ", "))
	}
	if len(res.Restart) > 0 {
		fmt.Println("needs a restart to take effect:", strings.Join(res.Restart, ", "))
	}
	return nil
}

func exitIP(s pool.SlotStatus) string {
	if s.DuplicateIP {
		return dash(s.ExitIP) + " (dup)"
	}
	return dash(s.ExitIP)
}
