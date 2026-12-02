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
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/proxy"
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

// Pool owns the slots, their tunnels and the listeners.
type Pool struct {
	cfg   *config.Config
	store *warp.Store
	log   *slog.Logger

	slots     []*Slot
	endpoints []netip.AddrPort
	pref      wg.IPPreference
	dns       []netip.Addr

	rr        atomic.Uint64
	regMu     sync.Mutex
	listeners []net.Listener
	started   time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New prepares a pool. endpoints may be nil (scanner results or the
// configured list are passed here, already resolved).
func New(cfg *config.Config, store *warp.Store, endpoints []netip.AddrPort, log *slog.Logger) (*Pool, error) {
	pref, err := wg.ParseIPPreference(cfg.Tunnel.IPPreference)
	if err != nil {
		return nil, err
	}
	p := &Pool{cfg: cfg, store: store, log: log, endpoints: endpoints, pref: pref}
	for _, s := range cfg.Tunnel.DNS {
		p.dns = append(p.dns, netip.MustParseAddr(s))
	}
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
		p.slots = append(p.slots, s)
	}
	return p, nil
}

// Slots returns the slots (read-only use).
func (p *Pool) Slots() []*Slot { return p.slots }

// Start opens all listeners, starts tunnels for existing accounts and kicks
// off background registration and health checking.
func (p *Pool) Start(ctx context.Context) error {
	p.ctx, p.cancel = context.WithCancel(ctx)
	p.started = time.Now()
	auth := proxy.Auth{Username: p.cfg.Auth.Username, Password: p.cfg.Auth.Password}

	listen := func(addr string, srv interface{ Serve(net.Listener) error }) error {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		p.listeners = append(p.listeners, ln)
		p.wg.Add(1)
		go func() { defer p.wg.Done(); _ = srv.Serve(ln) }()
		return nil
	}
	for _, s := range p.slots {
		pick := p.slotPicker(s)
		if s.SocksAddr != "" {
			if err := listen(s.SocksAddr, &proxy.SOCKS5{Pick: pick, Auth: auth, Log: p.log}); err != nil {
				p.Close()
				return fmt.Errorf("slot %d: %w", s.Index, err)
			}
		}
		if s.HTTPAddr != "" {
			if err := listen(s.HTTPAddr, &proxy.HTTP{Pick: pick, Auth: auth, Log: p.log}); err != nil {
				p.Close()
				return fmt.Errorf("slot %d: %w", s.Index, err)
			}
		}
	}
	if a := p.cfg.Pool.Socks; a != "" {
		if err := listen(a, &proxy.SOCKS5{Pick: p.poolPicker, Auth: auth, Log: p.log}); err != nil {
			p.Close()
			return fmt.Errorf("pool socks: %w", err)
		}
	}
	if a := p.cfg.Pool.HTTP; a != "" {
		if err := listen(a, &proxy.HTTP{Pick: p.poolPicker, Auth: auth, Log: p.log}); err != nil {
			p.Close()
			return fmt.Errorf("pool http: %w", err)
		}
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
			if err := p.startTunnel(s, a); err != nil {
				p.log.Error("tunnel failed to start", "slot", s.Index, "account", a.Short(), "err", err)
			}
		}(s, accounts[i])
	}
	startWG.Wait()

	if len(accounts) < len(p.slots) {
		if p.cfg.Warp.AutoRegister {
			p.wg.Add(1)
			go func() { defer p.wg.Done(); p.registerMissing() }()
		} else {
			p.log.Warn("not enough accounts and auto_register is off", "have", len(accounts), "want", len(p.slots))
		}
	}
	if p.cfg.Health.Interval > 0 {
		p.wg.Add(1)
		go func() { defer p.wg.Done(); p.healthLoop() }()
	}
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
		if s.tun != nil {
			s.tun.Close()
			s.tun = nil
		}
		s.mu.Unlock()
	}
	p.wg.Wait()
}

// --- tunnels -----------------------------------------------------------------

func (p *Pool) candidateEndpoints(a *warp.Account) []string {
	if len(p.endpoints) > 0 {
		out := make([]string, len(p.endpoints))
		for i, e := range p.endpoints {
			out[i] = e.String()
		}
		return out
	}
	var out []string
	if a != nil && a.Endpoint != "" {
		out = append(out, a.Endpoint)
	}
	for _, e := range FallbackEndpoints {
		if len(out) == 0 || out[0] != e {
			out = append(out, e)
		}
	}
	return out
}

func (p *Pool) resolveEndpoint(s *Slot, a *warp.Account) (netip.AddrPort, error) {
	cands := p.candidateEndpoints(a)
	s.mu.RLock()
	idx := s.endpointIdx
	s.mu.RUnlock()
	ctx, cancel := context.WithTimeout(p.ctx, 10*time.Second)
	defer cancel()
	var lastErr error
	for i := 0; i < len(cands); i++ {
		ep, err := netutil.ResolveAddrPort(ctx, cands[(idx+i)%len(cands)], false)
		if err == nil {
			return ep, nil
		}
		lastErr = err
	}
	return netip.AddrPort{}, lastErr
}

func (p *Pool) tunnelConfig(a *warp.Account, ep netip.AddrPort) (wg.TunnelConfig, error) {
	addrs, err := a.Addresses()
	if err != nil {
		return wg.TunnelConfig{}, err
	}
	res, ok := a.Reserved()
	n := p.cfg.Tunnel.Noise
	return wg.TunnelConfig{
		PrivateKey:  a.PrivateKey,
		PeerKey:     a.PeerKey,
		Addresses:   addrs,
		Endpoint:    ep,
		Reserved:    res,
		UseReserved: ok && p.cfg.Tunnel.Reserved,
		Keepalive:   p.cfg.Tunnel.Keepalive,
		Noise:       wg.NoiseConfig{Count: n.Count, MinSize: n.MinSize, MaxSize: n.MaxSize, Delay: n.Delay},
		Stack: wg.StackOptions{
			MTU:          p.cfg.Tunnel.MTU,
			TCPBufferMax: int(p.cfg.Tunnel.TCPBufferMax),
			DNS:          p.dns,
			Preference:   p.pref,
		},
		Logger: p.log.With("slot-account", a.Short()),
	}, nil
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

	ep, err := p.resolveEndpoint(s, a)
	if err == nil {
		var cfg wg.TunnelConfig
		if cfg, err = p.tunnelConfig(a, ep); err == nil {
			var t *wg.Tunnel
			if t, err = wg.Start(cfg); err == nil {
				s.mu.Lock()
				if p.ctx.Err() != nil {
					s.mu.Unlock()
					t.Close()
					return p.ctx.Err()
				}
				s.tun, s.state, s.lastErr = t, StateUp, ""
				s.mu.Unlock()
				p.log.Info("tunnel up", "slot", s.Index, "account", a.Short(), "endpoint", ep, "socks", s.SocksAddr)
				p.wg.Add(1)
				go func() {
					defer p.wg.Done()
					select {
					case <-time.After(1500 * time.Millisecond):
						p.checkSlot(s)
					case <-p.ctx.Done():
					}
				}()
				return nil
			}
		}
	}
	s.mu.Lock()
	s.state, s.lastErr = StateDown, err.Error()
	s.mu.Unlock()
	return err
}

// --- registration --------------------------------------------------------------

// register creates a new account: directly first, then through a healthy
// tunnel (handy when the API is filtered or rate-limited on the host IP).
func (p *Pool) register(ctx context.Context) (*warp.Account, error) {
	p.regMu.Lock()
	defer p.regMu.Unlock()
	try := func(dial warp.DialFunc) (*warp.Account, error) {
		c := warp.NewClient(dial)
		rctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		a, err := c.Register(rctx)
		if err != nil {
			return nil, err
		}
		if lic := p.cfg.Warp.License; lic != "" {
			if err := c.ApplyLicense(rctx, a, lic); err != nil {
				p.log.Warn("could not apply WARP+ license", "account", a.Short(), "err", err)
			}
		}
		return a, nil
	}
	a, err := try(nil)
	if err == nil {
		return a, nil
	}
	for _, s := range p.slots {
		if s.Healthy() {
			p.log.Debug("direct registration failed, retrying through tunnel", "slot", s.Index, "err", err)
			if a, err2 := try(s.DialContext); err2 == nil {
				return a, nil
			}
			break
		}
	}
	return nil, err
}

// spare returns a stored, unused, enabled account if there is one.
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
					p.log.Warn("Cloudflare rate limit hit, waiting before the next registration", "wait", p.cfg.Warp.RateLimitWait)
					if !p.sleep(p.cfg.Warp.RateLimitWait) {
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
		if !p.sleep(p.cfg.Warp.RegisterDelay) {
			return
		}
	}
}

// --- picking -------------------------------------------------------------------

func (p *Pool) slotPicker(s *Slot) proxy.Picker {
	return func(net.Addr) (proxy.Dialer, func(), error) {
		if !s.usable() {
			return nil, nil, proxy.ErrNoEgress
		}
		return s, s.acquire(), nil
	}
}

func (p *Pool) poolPicker(client net.Addr) (proxy.Dialer, func(), error) {
	s := p.pick(client)
	if s == nil {
		return nil, nil, proxy.ErrNoEgress
	}
	return s, s.acquire(), nil
}

func (p *Pool) pick(client net.Addr) *Slot {
	cands := make([]*Slot, 0, len(p.slots))
	for _, s := range p.slots {
		if s.Healthy() {
			cands = append(cands, s)
		}
	}
	if len(cands) == 0 { // nothing verified yet: best effort
		for _, s := range p.slots {
			if s.usable() {
				cands = append(cands, s)
			}
		}
	}
	if len(cands) == 0 {
		return nil
	}
	switch p.cfg.Pool.Strategy {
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
		return cands[int(p.rr.Add(1)-1)%len(cands)]
	}
}
