package pool

import (
	"errors"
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
		// The keeper, and any tunnel alone with its IP, has a unique IP:
		// its attempts and cooldown start from scratch next time.
		keeper := g[0]
		keeper.mu.Lock()
		keeper.ipAttempts, keeper.ipGiveUps = 0, 0
		keeper.mu.Unlock()
		for _, s := range g[1:] {
			p.changeIP(s, ip, keeper.Index)
		}
	}
}

// uniqueCooldown is how long a tunnel keeps a duplicate after giving up for
// the n-th time in a row: 30m, 1h, 2h, ... at most 12h.
func uniqueCooldown(n int) time.Duration {
	d := config.UniqueIPCooldown
	for i := 0; i < n && d < config.UniqueIPMaxCooldown; i++ {
		d *= 2
	}
	return min(d, config.UniqueIPMaxCooldown)
}

// changeIP makes one attempt to give s a different exit IP: a new endpoint
// first, then (if allowed) another free account, otherwise a rebuilt tunnel.
func (p *Pool) changeIP(s *Slot, ip string, keeper int) {
	cfg := p.conf()
	now := time.Now()
	max := cfg.UniqueIP.Attempts
	s.mu.Lock()
	if s.ipPending || now.Before(s.ipGiveUpUntil) {
		s.mu.Unlock()
		return
	}
	if s.ipAttempts >= max {
		wait := uniqueCooldown(s.ipGiveUps)
		s.ipAttempts = 0
		s.ipGiveUps++
		s.ipGiveUpUntil = now.Add(wait)
		s.mu.Unlock()
		p.log.Warn("could not get a unique exit IP; keeping the duplicate for now",
			"slot", s.Index, "exit_ip", ip, "same_as_slot", keeper, "attempts", max, "retry_in", wait)
		return
	}
	if p.ctx == nil || p.ctx.Err() != nil || !s.busy.CompareAndSwap(false, true) {
		s.mu.Unlock()
		return // a recovery is running; the next check decides again
	}
	s.ipAttempts++
	attempt := s.ipAttempts
	s.ipPending, s.ipChangedAt = true, time.Now()
	a, transport := s.acct, s.transport
	s.mu.Unlock()

	p.goSafe("unique ip", func() {
		defer s.busy.Store(false)
		if fresh := p.store.Lookup(a.PrivateKey); fresh != nil {
			a = fresh
		}
		canRotate := len(p.candidateEndpoints(a, transport)) > 1
		canSwap := cfg.UniqueIP.ReplaceAccounts && a.CanReplace() &&
			(p.spare() != nil || cfg.Warp.AutoRegister && p.uniqueBudgetLeft() > 0)
		var err error
		method := "rebuild"
		switch {
		case canRotate && (attempt <= 2 || !canSwap):
			method = "new endpoint"
			err = p.Rotate(s.Index)
		case canSwap:
			method = "new account"
			err = p.swapAccount(s)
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
	})
}

// uniqueBudgetLeft is how many accounts unique_ip may still register in the
// current hour.
func (p *Pool) uniqueBudgetLeft() int {
	p.budgetMu.Lock()
	defer p.budgetMu.Unlock()
	p.pruneBudgetLocked()
	return p.conf().UniqueIP.NewAccountsPerHour - len(p.uniqueRegs)
}

func (p *Pool) pruneBudgetLocked() {
	cut := time.Now().Add(-time.Hour)
	keep := p.uniqueRegs[:0]
	for _, t := range p.uniqueRegs {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	p.uniqueRegs = keep
}

func (p *Pool) takeUniqueBudget() bool {
	p.budgetMu.Lock()
	defer p.budgetMu.Unlock()
	p.pruneBudgetLocked()
	if len(p.uniqueRegs) >= p.conf().UniqueIP.NewAccountsPerHour {
		return false
	}
	p.uniqueRegs = append(p.uniqueRegs, time.Now())
	return true
}

var errUniqueBudget = errors.New("unique_ip.new_accounts_per_hour reached; waiting for spare accounts or the next hour")

// swapAccount moves the slot to a spare (or, within the hourly budget, a
// newly registered) account. The old account works fine, it only shares
// an exit IP, so it is kept as a spare for later instead of being thrown
// away; that also keeps the number of registrations low.
func (p *Pool) swapAccount(s *Slot) error {
	old := s.account()
	repl := p.spare()
	if repl == nil {
		if !p.conf().Warp.AutoRegister || !p.takeUniqueBudget() {
			return errUniqueBudget
		}
		var err error
		if repl, err = p.register(p.ctx); err != nil {
			return err
		}
		if err := p.store.Add(repl); err != nil {
			p.log.Error("cannot save account", "err", err)
		}
		p.log.Info("registered WARP account for a unique exit IP", "slot", s.Index, "account", repl.Short())
	}
	if old != nil {
		if err := p.store.Swap(old, repl); err != nil {
			p.log.Error("cannot save account", "err", err)
		}
	}
	p.log.Info("account swapped; the old one stays as a spare", "slot", s.Index, "old", shortOf(old), "new", repl.Short())
	s.mu.Lock()
	s.rotations = 0
	s.mu.Unlock()
	return p.startTunnel(s, repl)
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
