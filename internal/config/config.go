// Package config loads and validates the LightWarp YAML configuration.
package config

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Size is a byte size that accepts "4MiB", "512KB", "1g" or a plain number.
type Size int64

func (s *Size) UnmarshalYAML(n *yaml.Node) error {
	v, err := ParseSize(n.Value)
	if err != nil {
		return err
	}
	*s = Size(v)
	return nil
}

func (s Size) MarshalYAML() (any, error) { return FormatSize(int64(s)), nil }

// ParseSize parses human readable sizes (binary units).
func ParseSize(v string) (int64, error) {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" || v == "0" {
		return 0, nil
	}
	mult := int64(1)
	for _, u := range []struct {
		suffix string
		m      int64
	}{{"gib", 1 << 30}, {"gb", 1 << 30}, {"g", 1 << 30}, {"mib", 1 << 20}, {"mb", 1 << 20}, {"m", 1 << 20}, {"kib", 1 << 10}, {"kb", 1 << 10}, {"k", 1 << 10}, {"b", 1}} {
		if strings.HasSuffix(v, u.suffix) {
			mult = u.m
			v = strings.TrimSpace(strings.TrimSuffix(v, u.suffix))
			break
		}
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("bad size %q", v)
	}
	return int64(f * float64(mult)), nil
}

// FormatSize renders a size with a binary unit.
func FormatSize(n int64) string {
	switch {
	case n == 0:
		return "0"
	case n%(1<<30) == 0:
		return fmt.Sprintf("%dGiB", n>>30)
	case n%(1<<20) == 0:
		return fmt.Sprintf("%dMiB", n>>20)
	case n%(1<<10) == 0:
		return fmt.Sprintf("%dKiB", n>>10)
	}
	return strconv.FormatInt(n, 10)
}

// Config is the whole file.
type Config struct {
	DataDir string `yaml:"data_dir"`
	Count   int    `yaml:"count"`
	Listen  string `yaml:"listen"`
	// PublicHost is used in exported proxy URLs when listening on 0.0.0.0.
	PublicHost string `yaml:"public_host"`
	LogLevel   string `yaml:"log_level"`
	// MemoryLimit is a soft limit for the Go runtime (GOMEMLIMIT). 0 = auto.
	MemoryLimit Size `yaml:"memory_limit"`
	// MemoryTrim returns unused heap to the OS this often (0 = Go default).
	MemoryTrim time.Duration `yaml:"memory_trim"`
	// GCPercent is GOGC; lower uses less RAM and a bit more CPU.
	GCPercent int `yaml:"gc_percent"`
	// AllowOpenProxy lets LightWarp start even though a proxy port is
	// reachable from other hosts without auth, or the API without a token.
	AllowOpenProxy bool `yaml:"allow_open_proxy"`

	SocksBasePort int `yaml:"socks_base_port"`
	HTTPBasePort  int `yaml:"http_base_port"`

	Pool     PoolConfig     `yaml:"pool"`
	UniqueIP UniqueIPConfig `yaml:"unique_ip"`
	Proxy    ProxyConfig    `yaml:"proxy"`
	Auth     AuthConfig     `yaml:"auth"`
	API      APIConfig      `yaml:"api"`
	Warp     WarpConfig     `yaml:"warp"`
	Tunnel   TunnelConfig   `yaml:"tunnel"`
	Health   HealthConfig   `yaml:"health"`
}

type PoolConfig struct {
	Socks    string `yaml:"socks"`
	HTTP     string `yaml:"http"`
	Strategy string `yaml:"strategy"`
}

// UniqueIPConfig makes sure no two healthy tunnels share an exit IP.
type UniqueIPConfig struct {
	Enabled bool `yaml:"enabled"`
	// Attempts per tunnel before a duplicate is accepted (retried after
	// UniqueIPCooldown).
	Attempts int `yaml:"attempts"`
	// ReplaceAccounts allows swapping a free account for a spare or new one
	// when changing the endpoint does not give a new IP. The old account is
	// kept as a spare.
	ReplaceAccounts bool `yaml:"replace_accounts"`
	// NewAccountsPerHour caps how many accounts this feature may register
	// per hour over the whole pool (0 = only use spare accounts).
	NewAccountsPerHour int `yaml:"new_accounts_per_hour"`
}

// UniqueIPCooldown is how long LightWarp leaves a duplicate alone after
// running out of attempts the first time; it doubles each time the same
// tunnel gives up again, up to UniqueIPMaxCooldown.
const (
	UniqueIPCooldown    = 30 * time.Minute
	UniqueIPMaxCooldown = 12 * time.Hour
)

type ProxyConfig struct {
	IdleTimeout time.Duration `yaml:"idle_timeout"`
	MaxConns    int           `yaml:"max_conns"`
	// MaxConnsPerIP caps connections from one public client address (an
	// IPv6 client counts per /64); local and private clients are exempt.
	MaxConnsPerIP int `yaml:"max_conns_per_ip"`
}

type AuthConfig struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	// MaxFailures wrong logins in a row ban a public client address for
	// BanTime (0 = never ban). Also applies to the API token.
	MaxFailures int           `yaml:"max_failures"`
	BanTime     time.Duration `yaml:"ban_time"`
}

// Enabled reports whether proxy credentials are configured.
func (a AuthConfig) Enabled() bool { return a.Username != "" || a.Password != "" }

type APIConfig struct {
	Listen string `yaml:"listen"`
	Token  string `yaml:"token"`
	Pprof  bool   `yaml:"pprof"`
	// TLS serves the API over HTTPS with a self-signed certificate kept in
	// the data directory; clients pin its SHA-256 fingerprint.
	TLS bool `yaml:"tls"`
}

type WarpConfig struct {
	AutoRegister    bool          `yaml:"auto_register"`
	License         string        `yaml:"license"`
	RegisterDelay   time.Duration `yaml:"register_delay"`
	RateLimitWait   time.Duration `yaml:"rate_limit_wait"`
	ReplaceDead     bool          `yaml:"replace_dead"`
	DeleteOnReplace bool          `yaml:"delete_on_replace"`
}

type NoiseConfig struct {
	Count   int           `yaml:"count"`
	MinSize int           `yaml:"min_size"`
	MaxSize int           `yaml:"max_size"`
	Delay   time.Duration `yaml:"delay"`
}

// Transports.
const (
	TransportWireGuard = "wireguard"
	TransportMASQUE    = "masque"
)

// MasqueConfig tunes the MASQUE (HTTP/3) transport.
type MasqueConfig struct {
	// Endpoints overrides the MASQUE endpoints (host:port, UDP).
	Endpoints []string `yaml:"endpoints"`
	// SNI is the TLS server name sent to the MASQUE endpoint.
	SNI string `yaml:"sni"`
}

// DefaultMasqueSNI is what the official client sends.
const DefaultMasqueSNI = "consumer-masque.cloudflareclient.com"

type TunnelConfig struct {
	// Transport is "wireguard" (default) or "masque" (HTTP/3 over QUIC,
	// looks like ordinary HTTPS on UDP 443).
	Transport    string        `yaml:"transport"`
	Masque       MasqueConfig  `yaml:"masque"`
	Endpoints    []string      `yaml:"endpoints"`
	ScanOnStart  bool          `yaml:"scan_on_start"`
	MTU          int           `yaml:"mtu"`
	Keepalive    time.Duration `yaml:"keepalive"`
	DNS          []string      `yaml:"dns"`
	IPPreference string        `yaml:"ip_preference"`
	Reserved     bool          `yaml:"reserved"`
	TCPBufferMax Size          `yaml:"tcp_buffer_max"`
	Workers      int           `yaml:"workers"`
	Noise        NoiseConfig   `yaml:"noise"`
}

type HealthConfig struct {
	Interval      time.Duration `yaml:"interval"`
	Timeout       time.Duration `yaml:"timeout"`
	URL           string        `yaml:"url"`
	FailThreshold int           `yaml:"fail_threshold"`
	RotateLimit   int           `yaml:"rotate_limit"`
}

// Default returns the built-in defaults.
func Default() *Config {
	return &Config{
		DataDir:       "./data",
		Count:         4,
		Listen:        "127.0.0.1",
		LogLevel:      "info",
		MemoryTrim:    30 * time.Second,
		GCPercent:     50,
		SocksBasePort: 40001,
		HTTPBasePort:  0,
		Pool:          PoolConfig{Socks: "127.0.0.1:40000", HTTP: "127.0.0.1:41000", Strategy: "round_robin"},
		UniqueIP:      UniqueIPConfig{Attempts: 4, ReplaceAccounts: true, NewAccountsPerHour: 2},
		Proxy:         ProxyConfig{IdleTimeout: 10 * time.Minute, MaxConns: 4096, MaxConnsPerIP: 256},
		Auth:          AuthConfig{MaxFailures: 10, BanTime: 10 * time.Minute},
		API:           APIConfig{Listen: "127.0.0.1:9090"},
		Warp: WarpConfig{
			AutoRegister:  true,
			RegisterDelay: 3 * time.Second,
			RateLimitWait: 5 * time.Minute,
			ReplaceDead:   true,
		},
		Tunnel: TunnelConfig{
			Transport:    TransportWireGuard,
			Masque:       MasqueConfig{SNI: DefaultMasqueSNI},
			MTU:          1280,
			Keepalive:    25 * time.Second,
			DNS:          []string{"1.1.1.1", "1.0.0.1", "2606:4700:4700::1111"},
			IPPreference: "auto",
			Reserved:     true,
			TCPBufferMax: 4 << 20,
			Workers:      2,
			Noise:        NoiseConfig{MinSize: 10, MaxSize: 40, Delay: time.Millisecond},
		},
		Health: HealthConfig{
			Interval:      60 * time.Second,
			Timeout:       10 * time.Second,
			URL:           "https://www.cloudflare.com/cdn-cgi/trace",
			FailThreshold: 2,
			RotateLimit:   3,
		},
	}
}

// Load reads a YAML file on top of the defaults. An empty path returns the
// defaults.
func Load(path string) (*Config, error) {
	if path == "" {
		c := Default()
		return c, c.Validate()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Parse reads YAML on top of the defaults and validates the result.
func Parse(data []byte) (*Config, error) {
	c := Default()
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return c, c.Validate()
}

// Validate checks values and fills derived defaults.
func (c *Config) Validate() error {
	if c.Count < 1 || c.Count > 1000 {
		return fmt.Errorf("count must be between 1 and 1000 (got %d)", c.Count)
	}
	if c.Listen == "" {
		c.Listen = "127.0.0.1"
	}
	if net.ParseIP(c.Listen) == nil {
		return fmt.Errorf("listen must be an IP address (got %q)", c.Listen)
	}
	for name, base := range map[string]int{"socks_base_port": c.SocksBasePort, "http_base_port": c.HTTPBasePort} {
		if base < 0 || (base > 0 && base+c.Count-1 > 65535) {
			return fmt.Errorf("%s %d does not leave room for %d ports", name, base, c.Count)
		}
	}
	if c.SocksBasePort > 0 && c.HTTPBasePort > 0 {
		lo, hi := c.SocksBasePort, c.HTTPBasePort
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo+c.Count > hi {
			return errors.New("socks_base_port and http_base_port ranges overlap")
		}
	}
	switch c.Pool.Strategy {
	case "", "round_robin", "random", "least_conn", "sticky":
	default:
		return fmt.Errorf("pool.strategy must be round_robin, random, least_conn or sticky (got %q)", c.Pool.Strategy)
	}
	if len(c.Tunnel.Endpoints) == 0 {
		c.Tunnel.Endpoints = nil
	}
	for _, s := range c.Tunnel.DNS {
		if _, err := netip.ParseAddr(s); err != nil {
			return fmt.Errorf("tunnel.dns: %q is not an IP address", s)
		}
	}
	switch c.Tunnel.IPPreference {
	case "", "auto", "prefer-ipv4", "prefer_ipv4", "ipv4", "ipv4-only", "ipv4_only",
		"ipv6", "prefer-ipv6", "prefer_ipv6", "ipv6-only", "ipv6_only":
	default:
		return fmt.Errorf("tunnel.ip_preference must be auto, ipv4, ipv6 or ipv6-only (got %q)", c.Tunnel.IPPreference)
	}
	if c.Tunnel.MTU < 576 || c.Tunnel.MTU > 1500 {
		return fmt.Errorf("tunnel.mtu must be between 576 and 1500 (got %d)", c.Tunnel.MTU)
	}
	if c.UniqueIP.Attempts < 1 || c.UniqueIP.Attempts > 50 {
		return errors.New("unique_ip.attempts must be between 1 and 50")
	}
	if c.Proxy.IdleTimeout < 0 || c.Proxy.MaxConns < 0 || c.Proxy.MaxConnsPerIP < 0 {
		return errors.New("proxy.idle_timeout, proxy.max_conns and proxy.max_conns_per_ip must not be negative")
	}
	if c.Auth.MaxFailures < 0 || c.Auth.BanTime < 0 {
		return errors.New("auth.max_failures and auth.ban_time must not be negative")
	}
	if c.UniqueIP.NewAccountsPerHour < 0 {
		return errors.New("unique_ip.new_accounts_per_hour must not be negative")
	}
	switch c.Tunnel.Transport {
	case "", TransportWireGuard:
		c.Tunnel.Transport = TransportWireGuard
	case TransportMASQUE:
	default:
		return fmt.Errorf("tunnel.transport must be wireguard or masque (got %q)", c.Tunnel.Transport)
	}
	if c.Tunnel.Masque.SNI == "" {
		c.Tunnel.Masque.SNI = DefaultMasqueSNI
	}
	if len(c.Tunnel.Masque.Endpoints) == 0 {
		c.Tunnel.Masque.Endpoints = nil
	}
	for _, e := range c.Tunnel.Masque.Endpoints {
		if _, _, err := net.SplitHostPort(e); err != nil {
			return fmt.Errorf("tunnel.masque.endpoints: %q is not host:port", e)
		}
	}
	if c.Tunnel.Workers < 0 || c.Tunnel.Workers > 256 {
		return errors.New("tunnel.workers must be between 0 (all cores) and 256")
	}
	if c.Tunnel.Noise.Count < 0 || c.Tunnel.Noise.Count > 50 {
		return errors.New("tunnel.noise.count must be between 0 and 50")
	}
	if c.Tunnel.Noise.MinSize < 1 {
		c.Tunnel.Noise.MinSize = 1
	}
	if c.Tunnel.Noise.MaxSize < c.Tunnel.Noise.MinSize {
		c.Tunnel.Noise.MaxSize = c.Tunnel.Noise.MinSize
	}
	if c.Health.Interval > 0 && c.Health.Interval < 5*time.Second {
		return errors.New("health.interval must be 0 (disabled) or at least 5s")
	}
	if c.Health.Timeout <= 0 {
		c.Health.Timeout = 10 * time.Second
	}
	if c.Health.FailThreshold < 1 {
		c.Health.FailThreshold = 1
	}
	if c.GCPercent < 0 || c.GCPercent > 1000 {
		return errors.New("gc_percent must be between 0 (default) and 1000")
	}
	if c.MemoryTrim < 0 {
		c.MemoryTrim = 0
	}
	if c.Warp.RegisterDelay < 0 {
		c.Warp.RegisterDelay = 0
	}
	if c.Warp.RateLimitWait <= 0 {
		c.Warp.RateLimitWait = 5 * time.Minute
	}
	return nil
}

// loopbackOnly reports whether a listen address ("ip", "ip:port" or
// "host:port") is reachable from this host only.
func loopbackOnly(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// OpenListeners lists listeners other hosts could use without credentials:
// proxy ports without auth and the API without a token. LightWarp refuses to
// start with any of them unless allow_open_proxy is set.
func (c *Config) OpenListeners() []string {
	var out []string
	if !c.Auth.Enabled() {
		if (c.SocksBasePort > 0 || c.HTTPBasePort > 0) && !loopbackOnly(c.Listen) {
			out = append(out, "per-tunnel proxies on "+c.Listen+" (listen)")
		}
		if c.Pool.Socks != "" && !loopbackOnly(c.Pool.Socks) {
			out = append(out, "rotating SOCKS5 on "+c.Pool.Socks+" (pool.socks)")
		}
		if c.Pool.HTTP != "" && !loopbackOnly(c.Pool.HTTP) {
			out = append(out, "rotating HTTP on "+c.Pool.HTTP+" (pool.http)")
		}
	}
	if c.API.Listen != "" && c.API.Token == "" && !loopbackOnly(c.API.Listen) {
		out = append(out, "API on "+c.API.Listen+" without api.token (api.listen)")
	}
	return out
}

// CheckExposure returns an error when OpenListeners is not empty and
// allow_open_proxy is off.
func (c *Config) CheckExposure() error {
	open := c.OpenListeners()
	if len(open) == 0 || c.AllowOpenProxy {
		return nil
	}
	return fmt.Errorf("refusing to start an open proxy: %s %s reachable from other hosts without a password.\n"+
		"Set auth.username/auth.password (and api.token), or listen on 127.0.0.1, or, if a firewall\n"+
		"already protects these ports, set allow_open_proxy: true",
		strings.Join(open, ", "), map[bool]string{true: "is", false: "are"}[len(open) == 1])
}

// Sample is the commented config written by `lightwarp config`.
const Sample = `# LightWarp configuration. Every key is optional; these are the defaults.

data_dir: ./data          # accounts.json lives here
count: 4                  # number of WARP tunnels (one account each)
listen: 127.0.0.1         # IP for the per-account proxies; 0.0.0.0 to expose (set auth!)
public_host: ""           # host/IP shown by "lightwarp export" for 0.0.0.0 listeners ("" = auto)
log_level: info           # debug | info | warn | error
memory_limit: 0           # soft RAM limit for the Go runtime, e.g. 64MiB (0 = none)
memory_trim: 30s          # hand unused memory back to the OS this often (0 = Go default)
gc_percent: 50            # Go GC target (GOGC); lower = less RAM, slightly more CPU
allow_open_proxy: false   # start even if a proxy port is reachable from other hosts without auth
                          # (or the API without a token); only for ports a firewall protects

socks_base_port: 40001    # tunnel N gets a SOCKS5 port socks_base_port+N-1 (0 = off)
http_base_port: 0         # e.g. 41001 for per-tunnel HTTP proxies (0 = off)

pool:                     # shared ports that spread connections over all healthy tunnels
  socks: 127.0.0.1:40000  # "" disables
  http: 127.0.0.1:41000   # "" disables
  strategy: round_robin   # round_robin | random | least_conn | sticky (same client IP -> same tunnel)

unique_ip:                # give every tunnel its own exit IP (best effort)
  enabled: false
  attempts: 4             # changes per tunnel before accepting a duplicate (retried after 30m, 1h, 2h... 12h)
  replace_accounts: true  # may swap free accounts for spare/new ones (the old one is kept as a spare)
  new_accounts_per_hour: 2  # accounts this feature may register per hour, whole pool (0 = spares only)

proxy:
  idle_timeout: 10m       # close connections without traffic for this long (0 = never)
  max_conns: 4096         # concurrent client connections over all ports (0 = unlimited)
  max_conns_per_ip: 256   # per public client address, IPv6 per /64; local/private clients exempt (0 = unlimited)

auth:                     # applies to every SOCKS5/HTTP port; empty = no auth
  username: ""
  password: ""
  max_failures: 10        # wrong logins in a row that ban a public client address (0 = never; also api.token)
  ban_time: 10m

api:
  listen: 127.0.0.1:9090  # REST API + /metrics; "" disables (status/test/export need it)
  token: ""               # optional bearer token
  pprof: false            # expose /debug/pprof (memory profiling) behind the token
  tls: false              # HTTPS with a self-signed certificate (for the app over the Internet)

warp:
  auto_register: true     # create missing accounts automatically
  license: ""             # optional WARP+ key applied to new accounts
  register_delay: 3s      # pause between registrations
  rate_limit_wait: 5m     # back-off after Cloudflare answers HTTP 429
  replace_dead: true      # replace free accounts that keep failing
  delete_on_replace: false

tunnel:
  transport: wireguard    # wireguard | masque (HTTP/3 over QUIC: looks like HTTPS on UDP 443)
  masque:
    endpoints: []         # e.g. ["162.159.198.1:443"]; empty = from the account + Cloudflare defaults
    sni: consumer-masque.cloudflareclient.com
  endpoints: []           # WireGuard, e.g. ["162.159.192.1:2408", "188.114.97.3:4500"]; empty = default
  scan_on_start: false    # run the WireGuard endpoint scanner at start-up and use the fastest results
  mtu: 1280
  keepalive: 25s
  dns: [1.1.1.1, 1.0.0.1, "2606:4700:4700::1111"]  # resolved inside the tunnel
  ip_preference: auto     # auto (IPv4 first) | ipv4 | ipv6 (IPv6 first) | ipv6-only
  reserved: true          # send Cloudflare's client_id bytes
  tcp_buffer_max: 4MiB    # per-connection TCP buffer cap (lower = less RAM, less throughput)
  workers: 2              # crypto goroutines per tunnel (0 = one per CPU core)
  noise:                  # junk UDP packets before each handshake (helps against some DPI)
    count: 0              # 0 = off; try 5-10 on filtered networks
    min_size: 10
    max_size: 40
    delay: 1ms

health:
  interval: 60s           # 0 disables health checks
  timeout: 10s
  url: https://www.cloudflare.com/cdn-cgi/trace
  fail_threshold: 2       # failed checks before a tunnel is taken out of the pool
  rotate_limit: 3         # endpoint rotations before the account is replaced
`
