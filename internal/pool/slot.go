package pool

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iprodev/LightWarp/internal/proxy"
	"github.com/iprodev/LightWarp/internal/warp"
)

// Slot states.
const (
	StatePending  = "pending"  // waiting for an account
	StateStarting = "starting" // tunnel being built
	StateUp       = "up"       // tunnel running
	StateDown     = "down"     // tunnel failed to start
)

// Slot is one numbered proxy (port socks_base_port+Index-1). The account and
// tunnel behind it can change (endpoint rotation, account replacement) while
// the port stays the same.
type Slot struct {
	Index     int
	SocksAddr string
	HTTPAddr  string

	mu          sync.RWMutex
	acct        *warp.Account
	tun         tunnel
	transport   string // of the running tunnel
	state       string
	endpointIdx int
	lastErr     string

	// health
	healthy   bool
	checked   bool
	fails     int
	rotations int
	exitIP    string
	colo      string
	country   string
	latency   time.Duration
	lastCheck time.Time

	// unique_ip bookkeeping
	ipSince       time.Time // when exitIP last changed
	ipPending     bool      // a change was made; wait for the next check
	ipChangedAt   time.Time // only checks started after this verify it
	ipAttempts    int
	ipGiveUpUntil time.Time
	ipGiveUps     int // in a row; doubles the cooldown each time

	active   atomic.Int64
	total    atomic.Uint64
	busy     atomic.Bool // a recovery (rotate/replace) is running
	checking atomic.Bool

	// Passive health: consecutive dial failures that point at the tunnel.
	dialFails atomic.Int32
	onSuspect func()
}

// passiveThreshold tunnel-looking dial failures in a row trigger an
// immediate health check instead of waiting for the next interval.
const passiveThreshold = 3

// tunnelSuspect tells failures that may be the tunnel's fault (nothing came
// back: timeouts, DNS timeouts, no tunnel) from answers that prove the
// tunnel works (refused, NXDOMAIN, unreachable).
func tunnelSuspect(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, proxy.ErrNoEgress) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return dnsErr.IsTimeout || (dnsErr.IsTemporary && !dnsErr.IsNotFound)
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func (s *Slot) noteDial(err error) {
	if err == nil {
		s.dialFails.Store(0)
		return
	}
	if tunnelSuspect(err) && s.dialFails.Add(1)%passiveThreshold == 0 && s.onSuspect != nil {
		s.onSuspect()
	}
}

func (s *Slot) tunnel() tunnel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tun
}

func (s *Slot) account() *warp.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.acct
}

// Healthy reports the result of the last health check.
func (s *Slot) Healthy() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.healthy && s.tun != nil
}

func (s *Slot) usable() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tun != nil
}

// --- proxy.Dialer ------------------------------------------------------------

func (s *Slot) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	t := s.tunnel()
	if t == nil {
		return nil, proxy.ErrNoEgress
	}
	c, err := t.DialContext(ctx, network, address)
	if err != nil && s.tunnel() != t {
		// The tunnel was rebuilt or replaced while we dialed through it.
		err = fmt.Errorf("%w: tunnel restarted during dial: %v", proxy.ErrNoEgress, err)
	}
	if ctx.Err() == nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		s.noteDial(err) // a client that went away says nothing about the tunnel
	}
	return c, err
}

func (s *Slot) LookupHost(ctx context.Context, host string) ([]netip.Addr, error) {
	t := s.tunnel()
	if t == nil {
		return nil, proxy.ErrNoEgress
	}
	return t.LookupHost(ctx, host)
}

func (s *Slot) ListenPacket(v6 bool) (net.PacketConn, error) {
	t := s.tunnel()
	if t == nil {
		return nil, proxy.ErrNoEgress
	}
	return t.ListenPacket(v6)
}

func (s *Slot) acquire() func() {
	s.active.Add(1)
	s.total.Add(1)
	var once sync.Once
	return func() { once.Do(func() { s.active.Add(-1) }) }
}

// SlotStatus is the JSON view of a slot.
type SlotStatus struct {
	Index         int       `json:"index"`
	Socks         string    `json:"socks,omitempty"`
	HTTP          string    `json:"http,omitempty"`
	State         string    `json:"state"`
	Healthy       bool      `json:"healthy"`
	Checked       bool      `json:"checked"`
	Account       string    `json:"account,omitempty"`
	AccountType   string    `json:"account_type,omitempty"`
	Transport     string    `json:"transport,omitempty"`
	Endpoint      string    `json:"endpoint,omitempty"`
	ExitIP        string    `json:"exit_ip,omitempty"`
	Colo          string    `json:"colo,omitempty"`
	Country       string    `json:"country,omitempty"`
	LatencyMs     int64     `json:"latency_ms,omitempty"`
	LastCheck     time.Time `json:"last_check,omitempty"`
	LastHandshake time.Time `json:"last_handshake,omitempty"`
	RxBytes       uint64    `json:"rx_bytes"`
	TxBytes       uint64    `json:"tx_bytes"`
	ActiveConns   int64     `json:"active_conns"`
	TotalConns    uint64    `json:"total_conns"`
	DuplicateIP   bool      `json:"duplicate_ip,omitempty"` // an older tunnel has the same exit IP
	Fails         int       `json:"fails,omitempty"`
	Error         string    `json:"error,omitempty"`

	ipSince time.Time
}

func (s *Slot) status() SlotStatus {
	s.mu.RLock()
	st := SlotStatus{
		Index: s.Index, Socks: s.SocksAddr, HTTP: s.HTTPAddr, State: s.state,
		Healthy: s.healthy && s.tun != nil, Checked: s.checked,
		ExitIP: s.exitIP, Colo: s.colo, Country: s.country,
		LatencyMs: s.latency.Milliseconds(), LastCheck: s.lastCheck,
		Fails: s.fails, Error: s.lastErr, ipSince: s.ipSince,
	}
	if s.tun != nil {
		st.Transport = s.transport
	}
	if s.acct != nil {
		st.Account = s.acct.Short()
		st.AccountType = s.acct.AccountType
		if st.AccountType == "" {
			st.AccountType = s.acct.Source
		}
	}
	t := s.tun
	s.mu.RUnlock()
	if t != nil {
		st.Endpoint = t.Endpoint().String()
		ws := t.Stats()
		st.RxBytes, st.TxBytes, st.LastHandshake = ws.RxBytes, ws.TxBytes, ws.LastHandshake
	}
	st.ActiveConns = s.active.Load()
	st.TotalConns = s.total.Load()
	return st
}
