package pool

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/safe"
	"github.com/iprodev/LightWarp/internal/tun"
	"github.com/iprodev/LightWarp/internal/version"
	"github.com/iprodev/LightWarp/internal/warp"
)

// TraceResult is what Cloudflare's /cdn-cgi/trace reports about the egress.
type TraceResult struct {
	IP      string
	Colo    string
	Country string
	Warp    string
	Latency time.Duration
}

// Trace performs one HTTP request through dial and parses the trace output.
// Any 2xx/3xx answer counts as success for non-trace URLs.
func Trace(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error), url string) (TraceResult, error) {
	var r TraceResult
	tr := &http.Transport{
		DialContext:       func(ctx context.Context, n, a string) (net.Conn, error) { return dial(ctx, n, a) },
		DisableKeepAlives: true,
		ForceAttemptHTTP2: false,
	}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return r, err
	}
	req.Header.Set("User-Agent", "LightWarp/"+version.Version)
	start := time.Now()
	resp, err := (&http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}).Do(req)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	r.Latency = time.Since(start)
	if err != nil {
		return r, err
	}
	if resp.StatusCode >= 400 {
		return r, fmt.Errorf("health check: HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(strings.NewReader(string(body)))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "ip":
			r.IP = v
		case "colo":
			r.Colo = v
		case "loc":
			r.Country = v
		case "warp":
			r.Warp = v
		}
	}
	return r, nil
}

func (p *Pool) healthLoop() {
	for {
		// Re-read every round: health.interval can change on reload.
		iv := p.conf().Health.Interval
		wait := iv
		if wait <= 0 {
			wait = 30 * time.Second // disabled: look again later
		}
		select {
		case <-p.ctx.Done():
			return
		case <-time.After(wait):
		}
		if iv > 0 {
			p.restartDown()
			p.CheckAll()
		}
	}
}

// restartDown retries tunnels that failed to start, on the next endpoint.
func (p *Pool) restartDown() {
	for _, s := range p.slots {
		s.mu.Lock()
		down := s.state == StateDown && s.acct != nil
		a := s.acct
		if down {
			s.endpointIdx++
		}
		s.mu.Unlock()
		if !down || !s.busy.CompareAndSwap(false, true) {
			continue
		}
		p.goSafe("tunnel restart", func() {
			defer s.busy.Store(false)
			if err := p.startTunnel(s, a); err != nil {
				p.log.Warn("tunnel restart failed", "slot", s.Index, "err", err)
			}
		})
	}
}

// CheckAll health-checks every running slot (at most 8 at a time).
func (p *Pool) CheckAll() {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, s := range p.slots {
		if !s.usable() {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(s *Slot) {
			defer wg.Done()
			defer func() { <-sem }()
			defer safe.Recover(p.log, "health check")
			p.checkSlot(s)
		}(s)
	}
	wg.Wait()
}

func (p *Pool) checkSlot(s *Slot) {
	if !s.checking.CompareAndSwap(false, true) {
		return
	}
	defer s.checking.Store(false)
	t := s.tunnel()
	if t == nil {
		return
	}
	cfg := p.conf()
	started := time.Now()
	ctx, cancel := context.WithTimeout(p.ctx, cfg.Health.Timeout)
	res, err := Trace(ctx, t.DialContext, cfg.Health.URL)
	cancel()
	if p.ctx.Err() != nil {
		return
	}

	s.mu.Lock()
	if s.tun != t { // tunnel was swapped meanwhile
		s.mu.Unlock()
		return
	}
	s.lastCheck = time.Now()
	s.checked = true
	if started.After(s.ipChangedAt) {
		s.ipPending = false // this check saw the tunnel after the last change
	}
	if err == nil {
		recovered := !s.healthy && s.fails > 0
		s.healthy, s.fails, s.rotations, s.lastErr = true, 0, 0, ""
		if res.IP != s.exitIP {
			s.ipSince = s.lastCheck
		}
		s.exitIP, s.colo, s.country, s.latency = res.IP, res.Colo, res.Country, res.Latency
		s.mu.Unlock()
		if recovered {
			p.log.Info("tunnel recovered", "slot", s.Index, "exit_ip", res.IP, "colo", res.Colo)
		} else {
			p.log.Debug("health ok", "slot", s.Index, "exit_ip", res.IP, "colo", res.Colo, "latency", res.Latency)
		}
		if cfg.UniqueIP.Enabled {
			p.enforceUniqueIP()
		}
		return
	}
	s.fails++
	s.lastErr = err.Error()
	fails := s.fails
	if fails >= cfg.Health.FailThreshold {
		s.healthy = false
	}
	s.mu.Unlock()
	p.log.Warn("health check failed", "slot", s.Index, "fails", fails, "err", err)
	if fails >= cfg.Health.FailThreshold && p.ctx.Err() == nil {
		p.goSafe("tunnel recovery", func() { p.heal(s) })
	}
}

// heal rotates the endpoint first; after rotate_limit rotations it replaces
// a free account (or rebuilds the tunnel when it may not).
func (p *Pool) heal(s *Slot) {
	if !s.busy.CompareAndSwap(false, true) {
		return
	}
	defer s.busy.Store(false)

	cfg := p.conf()
	s.mu.Lock()
	rot, transport := s.rotations, s.transport
	s.mu.Unlock()
	a := s.account()
	if a == nil {
		return
	}
	// Decide on the stored version: a CLI command may have changed it
	// (e.g. `lightwarp license` upgraded it to WARP+) while we were running.
	if fresh := p.store.Lookup(a.PrivateKey); fresh != nil {
		a = fresh
		s.mu.Lock()
		if s.acct != nil && s.acct.PrivateKey == a.PrivateKey {
			s.acct = a
		}
		s.mu.Unlock()
	}
	if rot < cfg.Health.RotateLimit && len(p.candidateEndpoints(a, transport)) > 1 {
		if err := p.Rotate(s.Index); err != nil {
			p.log.Warn("endpoint rotation failed", "slot", s.Index, "err", err)
		}
		return
	}
	if cfg.Warp.ReplaceDead && a.CanReplace() && (cfg.Warp.AutoRegister || p.spare() != nil) {
		if err := p.replace(s, false); err == nil {
			return
		} else {
			p.log.Warn("account replacement failed", "slot", s.Index, "err", err)
		}
	}
	// Last resort: rebuild the tunnel from scratch and start the cycle again.
	s.mu.Lock()
	s.rotations = 0
	s.mu.Unlock()
	if err := p.startTunnel(s, a); err != nil {
		p.log.Warn("tunnel rebuild failed", "slot", s.Index, "err", err)
	}
}

func (p *Pool) slot(i int) (*Slot, error) {
	if i < 1 || i > len(p.slots) {
		return nil, fmt.Errorf("no slot %d (have %d)", i, len(p.slots))
	}
	return p.slots[i-1], nil
}

// Rotate moves a slot to its next candidate endpoint without rebuilding.
func (p *Pool) Rotate(i int) error {
	s, err := p.slot(i)
	if err != nil {
		return err
	}
	t := s.tunnel()
	a := s.account()
	if t == nil || a == nil {
		return errors.New("slot has no running tunnel")
	}
	s.mu.RLock()
	transport := s.transport
	s.mu.RUnlock()
	cands := p.candidateEndpoints(a, transport)
	if len(cands) < 2 {
		return errors.New("only one endpoint configured")
	}
	cur := t.Endpoint()
	ctx, cancel := context.WithTimeout(p.ctx, 10*time.Second)
	defer cancel()
	s.mu.Lock()
	start := s.endpointIdx
	s.mu.Unlock()
	for n := 1; n <= len(cands); n++ {
		idx := (start + n) % len(cands)
		ep, err := netutil.ResolveAddrPort(ctx, cands[idx], p.v6First())
		if err != nil || ep == cur {
			continue
		}
		if err := t.SetEndpoint(ep); err != nil {
			return err
		}
		s.mu.Lock()
		s.endpointIdx, s.rotations = idx, s.rotations+1
		s.mu.Unlock()
		p.log.Info("endpoint rotated", "slot", s.Index, "from", cur, "to", ep)
		p.goSafe("health check", func() {
			if p.sleep(2 * time.Second) {
				p.checkSlot(s)
			}
		})
		return nil
	}
	return errors.New("no other endpoint available")
}

// Replace swaps the slot's account for a spare or newly registered one.
func (p *Pool) Replace(i int) error {
	s, err := p.slot(i)
	if err != nil {
		return err
	}
	if !s.busy.CompareAndSwap(false, true) {
		return errors.New("slot is busy recovering, try again shortly")
	}
	defer s.busy.Store(false)
	return p.replace(s, true)
}

// replace gives the slot another account and drops the old one (it is
// considered dead).
func (p *Pool) replace(s *Slot, manual bool) error {
	old := s.account()
	repl := p.spare()
	if repl == nil {
		if !p.conf().Warp.AutoRegister && !manual {
			return errors.New("no spare account and auto_register is off")
		}
		var err error
		if repl, err = p.register(p.ctx); err != nil {
			return err
		}
	}
	if old != nil {
		if err := p.store.Replace(old, repl); err != nil {
			p.log.Error("cannot save account", "err", err)
		}
	} else if err := p.store.Add(repl); err != nil {
		p.log.Error("cannot save account", "err", err)
	}
	p.log.Info("account replaced", "slot", s.Index, "old", shortOf(old), "new", repl.Short())
	if old != nil && p.conf().Warp.DeleteOnReplace && old.CanReplace() {
		p.goSafe("account delete", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = warp.NewClient(nil).Delete(ctx, old)
		})
	}
	s.mu.Lock()
	s.rotations = 0
	s.mu.Unlock()
	return p.startTunnel(s, repl)
}

func shortOf(a *warp.Account) string {
	if a == nil {
		return ""
	}
	return a.Short()
}

// Check runs a health check for one slot now (0 = all) and waits for it.
func (p *Pool) Check(i int) error {
	if i == 0 {
		p.CheckAll()
		return nil
	}
	s, err := p.slot(i)
	if err != nil {
		return err
	}
	if !s.usable() {
		return errors.New("slot has no running tunnel")
	}
	p.checkSlot(s)
	return nil
}

// Status is the JSON document served at /api/status.
type Status struct {
	Version    string       `json:"version"`
	StartedAt  time.Time    `json:"started_at"`
	Uptime     string       `json:"uptime"`
	Count      int          `json:"count"`
	Up         int          `json:"up"`
	Healthy    int          `json:"healthy"`
	RSSBytes   uint64       `json:"rss_bytes,omitempty"`
	HeapBytes  uint64       `json:"heap_bytes"`
	Goroutines int          `json:"goroutines"`
	Clients    int          `json:"client_conns"`
	Rejected   uint64       `json:"rejected_conns"`
	Banned     uint64       `json:"banned_conns"`
	Transport  string       `json:"transport"`
	Failovers  uint64       `json:"failovers"`
	UniqueIPs  int          `json:"unique_exit_ips"`
	UniqueMode bool         `json:"unique_ip_mode"`
	PoolSocks  string       `json:"pool_socks,omitempty"`
	PoolHTTP   string       `json:"pool_http,omitempty"`
	Strategy   string       `json:"strategy"`
	VPN        *tun.Stats   `json:"vpn,omitempty"` // the app's VPN, while connected
	Slots      []SlotStatus `json:"slots"`
}

// Status builds a snapshot.
func (p *Pool) Status() Status {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	cfg := p.conf()
	st := Status{
		Version: version.Version, StartedAt: p.started,
		Uptime: time.Since(p.started).Truncate(time.Second).String(),
		Count:  len(p.slots), RSSBytes: rss(), HeapBytes: ms.HeapInuse,
		Goroutines: runtime.NumGoroutine(),
		Clients:    p.guard.Active(), Rejected: p.guard.Rejected(), Banned: p.guard.Banned(),
		Failovers: p.failovers.Load(), Transport: cfg.Tunnel.Transport,
		PoolSocks: cfg.Pool.Socks, PoolHTTP: cfg.Pool.HTTP, Strategy: cfg.Pool.Strategy,
	}
	if st.Strategy == "" {
		st.Strategy = "round_robin"
	}
	ips := map[string]bool{}
	for _, s := range p.slots {
		ss := s.status()
		if ss.State == StateUp {
			st.Up++
		}
		if ss.Healthy {
			st.Healthy++
			if ss.ExitIP != "" {
				ips[ss.ExitIP] = true
			}
		}
		st.Slots = append(st.Slots, ss)
	}
	st.UniqueIPs = len(ips)
	markDuplicates(st.Slots)
	st.UniqueMode = cfg.UniqueIP.Enabled
	if t := p.vpn.Load(); t != nil {
		vs := t.Stats()
		st.VPN = &vs
	}
	return st
}
