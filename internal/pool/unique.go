package pool

import (
	"sort"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
)

// enforceUniqueIP looks for healthy tunnels that share an exit IP. In each
// group the tunnel that has had the IP longest keeps it (so a port's IP stays
// stable); every other one is changed. It runs after each successful health
// check, so a change is verified by the next check of that tunnel.
func (p *Pool) enforceUniqueIP() {
	p.uniqMu.Lock()
	defer p.uniqMu.Unlock()

	groups := map[string][]*Slot{}
	for _, s := range p.slots {
		s.mu.RLock()
		ok := s.healthy && s.tun != nil && s.exitIP != ""
		ip := s.exitIP
		s.mu.RUnlock()
		if ok {
			groups[ip] = append(groups[ip], s)
		}
	}
	for ip, g := range groups {
		sort.Slice(g, func(i, j int) bool {
			g[i].mu.RLock()
			a := g[i].ipSince
			g[i].mu.RUnlock()
			g[j].mu.RLock()
			b := g[j].ipSince
			g[j].mu.RUnlock()
			if !a.Equal(b) {
				return a.Before(b)
			}
			return g[i].Index < g[j].Index
		})
		keeper := g[0]
		keeper.mu.Lock()
		keeper.ipAttempts = 0
		keeper.mu.Unlock()
		for _, s := range g[1:] {
			p.changeIP(s, ip, keeper.Index)
		}
	}
}

// changeIP makes one attempt to give s a different exit IP: a new endpoint
// first, then (if allowed) a fresh free account, otherwise a rebuilt tunnel.
func (p *Pool) changeIP(s *Slot, ip string, keeper int) {
	now := time.Now()
	max := p.cfg.UniqueIP.Attempts
	s.mu.Lock()
	if s.ipPending || now.Before(s.ipGiveUpUntil) {
		s.mu.Unlock()
		return
	}
	if s.ipAttempts >= max {
		s.ipAttempts = 0
		s.ipGiveUpUntil = now.Add(config.UniqueIPCooldown)
		s.mu.Unlock()
		p.log.Warn("could not get a unique exit IP; keeping the duplicate for now",
			"slot", s.Index, "exit_ip", ip, "same_as_slot", keeper, "attempts", max, "retry_in", config.UniqueIPCooldown)
		return
	}
	if p.ctx == nil || p.ctx.Err() != nil || !s.busy.CompareAndSwap(false, true) {
		s.mu.Unlock()
		return // a recovery is running; the next check decides again
	}
	s.ipAttempts++
	attempt := s.ipAttempts
	s.ipPending, s.ipChangedAt = true, time.Now()
	a := s.acct
	s.mu.Unlock()

	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		defer s.busy.Store(false)
		if fresh := p.store.Lookup(a.PrivateKey); fresh != nil {
			a = fresh
		}
		canRotate := len(p.candidateEndpoints(a)) > 1
		canReplace := p.cfg.UniqueIP.ReplaceAccounts && a.CanReplace() &&
			(p.cfg.Warp.AutoRegister || p.spare() != nil)
		var err error
		method := "rebuild"
		switch {
		case canRotate && (attempt <= 2 || !canReplace):
			method = "new endpoint"
			err = p.Rotate(s.Index)
		case canReplace:
			method = "new account"
			err = p.replace(s, false)
		default:
			err = p.startTunnel(s, a)
		}
		p.log.Info("exit IP already used by another tunnel, changing it",
			"slot", s.Index, "exit_ip", ip, "same_as_slot", keeper, "method", method, "attempt", attempt, "of", max)
		if err != nil {
			p.log.Warn("exit IP change failed", "slot", s.Index, "method", method, "err", err)
			s.mu.Lock()
			s.ipPending = false
			s.mu.Unlock()
		}
	}()
}

// markDuplicates flags, in each group of healthy tunnels sharing an exit IP,
// every tunnel except the one that has had the IP longest.
func markDuplicates(slots []SlotStatus) {
	groups := map[string][]int{}
	for i, s := range slots {
		if s.Healthy && s.ExitIP != "" {
			groups[s.ExitIP] = append(groups[s.ExitIP], i)
		}
	}
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool {
			a, b := slots[g[i]], slots[g[j]]
			if !a.ipSince.Equal(b.ipSince) {
				return a.ipSince.Before(b.ipSince)
			}
			return a.Index < b.Index
		})
		for _, i := range g[1:] {
			slots[i].DuplicateIP = true
		}
	}
}
