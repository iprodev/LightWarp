// Package api serves the local management API and Prometheus metrics.
package api

import (
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/proxy"
)

// Backend is what the API serves; *pool.Pool implements it.
type Backend interface {
	Status() pool.Status
	Check(slot int) error
	Rotate(slot int) error
	Replace(slot int) error
}

// Server is the management API.
type Server struct {
	Pool  Backend
	Token string
	Log   *slog.Logger
	// PublicHost replaces 0.0.0.0/:: in exported proxy URLs. When empty, the
	// host the API was reached at is used if it is not loopback, then the
	// host's outbound IP address.
	PublicHost string
	Auth       [2]string // username, password for exported URLs
	// Pprof exposes /debug/pprof (behind the token) for memory profiling.
	Pprof bool
	// Reload re-reads the configuration (POST /api/reload); nil disables
	// the endpoint.
	Reload func() (ReloadResult, error)
	// Bans holds failed token attempts per client address (nil = no bans).
	Bans *proxy.Guard
	// Manage enables the full-control endpoints (accounts, config, doctor,
	// logs, restart); nil leaves them out.
	Manage Manager
	// TLS serves HTTPS with this certificate (api.tls); nil = plain HTTP.
	TLS *tls.Certificate
	// Shutdown stops LightWarp (POST /api/shutdown); nil disables the
	// endpoint. The app uses it for an engine it cannot signal (one
	// running with administrator rights for the VPN).
	Shutdown func()

	live atomic.Pointer[liveSettings]
	srv  *http.Server
}

// ReloadResult is the answer of POST /api/reload.
type ReloadResult struct {
	Changed []string `json:"changed"`
	Restart []string `json:"restart_required,omitempty"`
}

// liveSettings can change while the server runs (config reload).
type liveSettings struct {
	token      string
	publicHost string
	auth       [2]string
}

// Update replaces the token and the values used in exported URLs.
func (s *Server) Update(token, publicHost string, auth [2]string) {
	s.live.Store(&liveSettings{token: token, publicHost: publicHost, auth: auth})
}

func (s *Server) settings() *liveSettings {
	if l := s.live.Load(); l != nil {
		return l
	}
	return &liveSettings{token: s.Token, publicHost: s.PublicHost, auth: s.Auth}
}

// Start listens on addr.
func (s *Server) Start(addr string) error {
	if s.live.Load() == nil {
		s.Update(s.Token, s.PublicHost, s.Auth)
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /metrics", s.auth(s.metrics))
	mux.HandleFunc("GET /api/status", s.auth(s.status))
	mux.HandleFunc("GET /api/export", s.auth(s.export))
	mux.HandleFunc("POST /api/check", s.auth(s.action(func(int) error { return s.Pool.Check(0) }, false)))
	mux.HandleFunc("POST /api/slots/{n}/check", s.auth(s.action(s.Pool.Check, true)))
	mux.HandleFunc("POST /api/slots/{n}/rotate", s.auth(s.action(s.Pool.Rotate, true)))
	mux.HandleFunc("POST /api/slots/{n}/replace", s.auth(s.action(s.Pool.Replace, true)))
	if s.Reload != nil {
		mux.HandleFunc("POST /api/reload", s.auth(s.reload))
	}
	if s.Shutdown != nil {
		mux.HandleFunc("POST /api/shutdown", s.auth(func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusAccepted, map[string]bool{"stopping": true})
			go func() {
				time.Sleep(200 * time.Millisecond) // let the answer out first
				s.Shutdown()
			}()
		}))
	}
	if s.Manage != nil {
		s.routeManager(mux)
	}
	if s.Pprof {
		mux.HandleFunc("GET /debug/pprof/", s.auth(pprof.Index))
		mux.HandleFunc("GET /debug/pprof/profile", s.auth(pprof.Profile))
		mux.HandleFunc("GET /debug/pprof/symbol", s.auth(pprof.Symbol))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	if s.TLS != nil {
		ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{*s.TLS}, MinVersion: tls.VersionTLS12})
	}
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 64 << 10,
		ErrorLog: slog.NewLogLogger(s.Log.Handler(), slog.LevelError)}
	go func() { _ = s.srv.Serve(ln) }()
	return nil
}

// Close stops the server.
func (s *Server) Close() {
	if s.srv != nil {
		_ = s.srv.Close()
	}
}

func remoteAddr(r *http.Request) net.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return nil
	}
	return net.TCPAddrFromAddrPort(ap)
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token := s.settings().token; token != "" {
			client := remoteAddr(r)
			if s.Bans.IsBanned(client) {
				http.Error(w, "too many wrong tokens, try again later", http.StatusTooManyRequests)
				return
			}
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if got == "" {
				got = r.URL.Query().Get("token")
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				if got != "" {
					if banned, until := s.Bans.LoginFailed(client); banned {
						s.Log.Warn("API client banned after repeated wrong tokens (auth.max_failures)", "client", r.RemoteAddr, "until", until.Format(time.RFC3339))
					}
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			s.Bans.LoginOK(client)
		}
		h(w, r)
	}
}

func (s *Server) reload(w http.ResponseWriter, _ *http.Request) {
	res, err := s.Reload()
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// healthz answers 200 when at least ?min= tunnels are healthy (default 1;
// "all" requires every tunnel), 503 otherwise.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	st := s.Pool.Status()
	need := 1
	switch m := r.URL.Query().Get("min"); m {
	case "":
	case "all":
		need = st.Count
	default:
		n, err := strconv.Atoi(m)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "min must be a positive number or all"})
			return
		}
		need = min(n, st.Count)
	}
	code := http.StatusOK
	if st.Healthy < need || st.Healthy == 0 {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]int{"healthy": st.Healthy, "count": st.Count, "required": need})
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Pool.Status())
}

func (s *Server) action(fn func(int) error, needSlot bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n := 0
		if needSlot {
			var err error
			if n, err = strconv.Atoi(r.PathValue("n")); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad slot number"})
				return
			}
		}
		if err := fn(n); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if needSlot {
			for _, ss := range s.Pool.Status().Slots {
				if ss.Index == n {
					writeJSON(w, http.StatusOK, ss)
					return
				}
			}
		}
		writeJSON(w, http.StatusOK, s.Pool.Status())
	}
}

func isLocalHost(h string) bool {
	if h == "" || strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

// exportHost picks the address to put into URLs of proxies that listen on
// 0.0.0.0/::. Order: ?host=, public_host, the Host the API was called with,
// the host's outbound IP.
func (s *Server) exportHost(r *http.Request) string {
	if h := r.URL.Query().Get("host"); h != "" {
		return h
	}
	if ph := s.settings().publicHost; ph != "" {
		return ph
	}
	if h, _, err := net.SplitHostPort(r.Host); err == nil && !isLocalHost(h) {
		return h
	} else if err != nil && !isLocalHost(r.Host) {
		return r.Host
	}
	if ip, err := netutil.OutboundIP(); err == nil {
		return ip.String()
	}
	return ""
}

func (s *Server) proxyURL(scheme, addr, publicHost string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() && publicHost != "" {
		host = publicHost
	}
	cred := ""
	if a := s.settings().auth; a[0] != "" || a[1] != "" {
		cred = url.UserPassword(a[0], a[1]).String() + "@"
	}
	return scheme + "://" + cred + net.JoinHostPort(host, port)
}

// export lists proxy URLs: ?format=list (default), json, or socks/http only
// with ?type=socks|http. ?healthy=1 limits the list to healthy tunnels.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	onlyHealthy := q.Get("healthy") == "1" || q.Get("healthy") == "true"
	typ := q.Get("type")
	st := s.Pool.Status()
	pub := s.exportHost(r)
	type item struct {
		Slot    int    `json:"slot"`
		Type    string `json:"type"`
		URL     string `json:"url"`
		Healthy bool   `json:"healthy"`
		ExitIP  string `json:"exit_ip,omitempty"`
	}
	var items []item
	for _, ss := range st.Slots {
		if onlyHealthy && !ss.Healthy {
			continue
		}
		if ss.Socks != "" && typ != "http" {
			items = append(items, item{ss.Index, "socks5", s.proxyURL("socks5", ss.Socks, pub), ss.Healthy, ss.ExitIP})
		}
		if ss.HTTP != "" && typ != "socks" {
			items = append(items, item{ss.Index, "http", s.proxyURL("http", ss.HTTP, pub), ss.Healthy, ss.ExitIP})
		}
	}
	if q.Get("format") == "json" {
		writeJSON(w, http.StatusOK, map[string]any{
			"pool_socks": s.proxyURL("socks5", st.PoolSocks, pub),
			"pool_http":  s.proxyURL("http", st.PoolHTTP, pub),
			"proxies":    items,
		})
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, it := range items {
		fmt.Fprintln(w, it.URL)
	}
}

func (s *Server) metrics(w http.ResponseWriter, _ *http.Request) {
	st := s.Pool.Status()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	b := &strings.Builder{}
	gauge := func(name, help string) { fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name) }
	counter := func(name, help string) { fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s counter\n", name, help, name) }

	gauge("lightwarp_tunnels", "Configured tunnels.")
	fmt.Fprintf(b, "lightwarp_tunnels %d\n", st.Count)
	gauge("lightwarp_tunnels_healthy", "Tunnels that passed the last health check.")
	fmt.Fprintf(b, "lightwarp_tunnels_healthy %d\n", st.Healthy)
	gauge("lightwarp_resident_memory_bytes", "Process RSS.")
	fmt.Fprintf(b, "lightwarp_resident_memory_bytes %d\n", st.RSSBytes)
	gauge("lightwarp_heap_inuse_bytes", "Go heap in use.")
	fmt.Fprintf(b, "lightwarp_heap_inuse_bytes %d\n", st.HeapBytes)

	counter("lightwarp_failovers_total", "Rotating-port dials moved to another tunnel.")
	fmt.Fprintf(b, "lightwarp_failovers_total %d\n", st.Failovers)
	gauge("lightwarp_client_connections", "Client connections being served.")
	fmt.Fprintf(b, "lightwarp_client_connections %d\n", st.Clients)
	counter("lightwarp_rejected_connections_total", "Clients refused by proxy.max_conns or proxy.max_conns_per_ip.")
	fmt.Fprintf(b, "lightwarp_rejected_connections_total %d\n", st.Rejected)
	counter("lightwarp_banned_connections_total", "Connections refused because the client was banned after wrong logins.")
	fmt.Fprintf(b, "lightwarp_banned_connections_total %d\n", st.Banned)

	gauge("lightwarp_unique_exit_ips", "Distinct exit IPs among healthy tunnels.")
	fmt.Fprintf(b, "lightwarp_unique_exit_ips %d\n", st.UniqueIPs)

	gauge("lightwarp_tunnel_up", "1 if the tunnel is healthy.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_up{slot=\"%d\"} %d\n", ss.Index, boolInt(ss.Healthy))
	}
	gauge("lightwarp_tunnel_info", "Transport of each running tunnel (wireguard or masque).")
	for _, ss := range st.Slots {
		if ss.Transport != "" {
			fmt.Fprintf(b, "lightwarp_tunnel_info{slot=\"%d\",transport=\"%s\"} 1\n", ss.Index, ss.Transport)
		}
	}
	gauge("lightwarp_tunnel_duplicate_ip", "1 if an older tunnel has the same exit IP.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_duplicate_ip{slot=\"%d\"} %d\n", ss.Index, boolInt(ss.DuplicateIP))
	}
	gauge("lightwarp_tunnel_latency_seconds", "Latency of the last health check.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_latency_seconds{slot=\"%d\"} %.3f\n", ss.Index, float64(ss.LatencyMs)/1000)
	}
	gauge("lightwarp_tunnel_active_connections", "Open client connections.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_active_connections{slot=\"%d\"} %d\n", ss.Index, ss.ActiveConns)
	}
	counter("lightwarp_tunnel_connections_total", "Client connections handled.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_connections_total{slot=\"%d\"} %d\n", ss.Index, ss.TotalConns)
	}
	counter("lightwarp_tunnel_rx_bytes_total", "WireGuard bytes received.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_rx_bytes_total{slot=\"%d\"} %d\n", ss.Index, ss.RxBytes)
	}
	counter("lightwarp_tunnel_tx_bytes_total", "WireGuard bytes sent.")
	for _, ss := range st.Slots {
		fmt.Fprintf(b, "lightwarp_tunnel_tx_bytes_total{slot=\"%d\"} %d\n", ss.Index, ss.TxBytes)
	}
	_, _ = w.Write([]byte(b.String()))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
