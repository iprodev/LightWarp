package proxy

import (
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// Settings are the front-end options that may change while the proxies run
// (config reload). Connections use the settings that were current when they
// were accepted.
type Settings struct {
	Auth Auth
	// IdleTimeout closes a proxied connection after this long without
	// traffic in either direction, including half-closed ones (0 = never).
	IdleTimeout time.Duration
	// MaxConns caps concurrent client connections over all listeners that
	// share the Guard (0 = unlimited).
	MaxConns int
	// MaxConnsPerIP caps concurrent connections from one public client
	// address; IPv6 clients count per /64 (0 = unlimited).
	MaxConnsPerIP int
	// AuthFailures wrong logins in a row from one public address ban that
	// address for BanTime (0 = never ban).
	AuthFailures int
	BanTime      time.Duration
}

// Guard admits client connections for all front-ends: it enforces the
// connection limits and login bans and holds the current Settings. A nil
// *Guard means no authentication and no limits.
//
// Loopback, private (RFC 1918, ULA), link-local and CGNAT/Tailscale client
// addresses are exempt from the per-IP limit and from bans: behind Docker's
// port publishing or a NAT every local client shows up with the same address,
// and one typo must not lock all of them out.
type Guard struct {
	set      atomic.Pointer[Settings]
	active   atomic.Int64
	rejected atomic.Uint64 // refused by MaxConns or MaxConnsPerIP
	banned   atomic.Uint64 // refused because the address is banned
	lastWarn atomic.Int64

	mu    sync.Mutex
	perIP map[netip.Addr]int
	fails map[netip.Addr]*failState

	// trusted reports addresses exempt from per-IP limits and bans
	// (replaced in tests).
	trusted func(netip.Addr) bool
}

type failState struct {
	count int
	last  time.Time
	until time.Time // banned until
}

// maxFailEntries bounds the memory used to remember failed logins.
const maxFailEntries = 16384

// NewGuard returns a Guard with the given settings.
func NewGuard(s Settings) *Guard {
	g := &Guard{perIP: map[netip.Addr]int{}, fails: map[netip.Addr]*failState{}, trusted: trustedAddr}
	g.Update(s)
	return g
}

// SetTrusted replaces the rule for exempt client addresses (the default
// exempts loopback, private, link-local and CGNAT addresses). Used by tests.
func (g *Guard) SetTrusted(trusted func(netip.Addr) bool) { g.trusted = trusted }

var noSettings = &Settings{}

// Update replaces the settings; new connections use them right away.
func (g *Guard) Update(s Settings) {
	c := s
	g.set.Store(&c)
}

// Settings returns the current settings.
func (g *Guard) Settings() Settings { return *g.settings() }

func (g *Guard) settings() *Settings {
	if g == nil {
		return noSettings
	}
	return g.set.Load()
}

// Active is the number of client connections being served.
func (g *Guard) Active() int {
	if g == nil {
		return 0
	}
	return int(g.active.Load())
}

// Rejected counts connections refused by max_conns or max_conns_per_ip.
func (g *Guard) Rejected() uint64 {
	if g == nil {
		return 0
	}
	return g.rejected.Load()
}

// Banned counts connections refused because their address was banned.
func (g *Guard) Banned() uint64 {
	if g == nil {
		return 0
	}
	return g.banned.Load()
}

// clientKey is the unit limits apply to: the IPv4 address or the IPv6 /64.
func clientKey(addr net.Addr) netip.Addr {
	var ip netip.Addr
	switch a := addr.(type) {
	case *net.TCPAddr:
		ip, _ = netip.AddrFromSlice(a.IP)
	case *net.UDPAddr:
		ip, _ = netip.AddrFromSlice(a.IP)
	default:
		if addr != nil {
			if ap, err := netip.ParseAddrPort(addr.String()); err == nil {
				ip = ap.Addr()
			}
		}
	}
	ip = ip.Unmap()
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.Addr()
		}
	}
	return ip
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func trustedAddr(ip netip.Addr) bool {
	return !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsUnspecified() || cgnat.Contains(ip)
}

// ticket is what admit hands out and release takes back.
type ticket struct {
	key     netip.Addr
	counted bool // counted against the per-IP limit
}

// refusal says why admit turned a connection away.
type refusal int

const (
	admitted refusal = iota
	refusedTotal
	refusedPerIP
	refusedBanned
)

func (g *Guard) admit(addr net.Addr) (ticket, refusal) {
	if g == nil {
		return ticket{}, admitted
	}
	s := g.settings()
	key := clientKey(addr)
	t := ticket{key: key}
	public := !g.trusted(key)
	if public {
		g.mu.Lock()
		if f := g.fails[key]; f != nil && time.Now().Before(f.until) {
			g.mu.Unlock()
			g.banned.Add(1)
			return t, refusedBanned
		}
		g.mu.Unlock()
	}
	if n := g.active.Add(1); s.MaxConns > 0 && n > int64(s.MaxConns) {
		g.active.Add(-1)
		g.rejected.Add(1)
		return t, refusedTotal
	}
	if public && s.MaxConnsPerIP > 0 {
		g.mu.Lock()
		if g.perIP[key] >= s.MaxConnsPerIP {
			g.mu.Unlock()
			g.active.Add(-1)
			g.rejected.Add(1)
			return t, refusedPerIP
		}
		g.perIP[key]++
		g.mu.Unlock()
		t.counted = true
	}
	return t, admitted
}

func (g *Guard) release(t ticket) {
	if g == nil {
		return
	}
	g.active.Add(-1)
	if t.counted {
		g.mu.Lock()
		if g.perIP[t.key]--; g.perIP[t.key] <= 0 {
			delete(g.perIP, t.key)
		}
		g.mu.Unlock()
	}
}

// IsBanned reports whether a client address is banned right now.
func (g *Guard) IsBanned(addr net.Addr) bool {
	if g == nil {
		return false
	}
	key := clientKey(addr)
	if g.trusted(key) {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	f := g.fails[key]
	return f != nil && time.Now().Before(f.until)
}

// LoginFailed records a wrong username/password (or API token). It reports
// whether this failure got the address banned.
func (g *Guard) LoginFailed(addr net.Addr) (banned bool, until time.Time) {
	if g == nil {
		return false, time.Time{}
	}
	s := g.settings()
	key := clientKey(addr)
	if s.AuthFailures <= 0 || s.BanTime <= 0 || g.trusted(key) {
		return false, time.Time{}
	}
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	f := g.fails[key]
	if f == nil {
		if len(g.fails) >= maxFailEntries {
			g.pruneLocked(now)
		}
		f = &failState{}
		g.fails[key] = f
	}
	if now.Sub(f.last) > s.BanTime {
		f.count = 0 // old failures are forgotten
	}
	f.count++
	f.last = now
	if f.count >= s.AuthFailures {
		f.count = 0
		f.until = now.Add(s.BanTime)
		return true, f.until
	}
	return false, time.Time{}
}

// LoginOK forgets earlier failures of the address.
func (g *Guard) LoginOK(addr net.Addr) {
	if g == nil {
		return
	}
	key := clientKey(addr)
	g.mu.Lock()
	if f := g.fails[key]; f != nil && time.Now().After(f.until) {
		delete(g.fails, key)
	}
	g.mu.Unlock()
}

// pruneLocked drops expired entries and, if that is not enough, arbitrary
// ones, so a flood from many addresses cannot grow the map without bound.
func (g *Guard) pruneLocked(now time.Time) {
	ban := g.settings().BanTime
	for k, f := range g.fails {
		if now.After(f.until) && now.Sub(f.last) > ban {
			delete(g.fails, k)
		}
	}
	// Still full: forget pending failures first, active bans last.
	for _, keepBans := range []bool{true, false} {
		for k, f := range g.fails {
			if len(g.fails) < maxFailEntries/2 {
				return
			}
			if !keepBans || now.After(f.until) {
				delete(g.fails, k)
			}
		}
	}
}
