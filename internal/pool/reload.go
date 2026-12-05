package pool

import (
	"net/netip"
	"reflect"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/wg"
)

// Reload switches the running pool to a new configuration.
//
// Credentials, limits, the pool strategy and the health, unique_ip and warp
// settings apply at once. Tunnel settings (transport, MTU, DNS, ...) apply
// by rebuilding the tunnels one after the other. What needs new listeners
// or another number of tunnels (data_dir, count, listen addresses, ports,
// api.listen, api.tls) keeps its running value; those keys are returned in
// restart.
//
// A configuration that would expose a proxy without a password is refused
// and nothing changes.
func (p *Pool) Reload(next *config.Config) (changed, restart []string, err error) {
	old := p.conf()
	n := *next
	keep := func(name string, differs bool, revert func()) {
		if differs {
			restart = append(restart, name)
			revert()
		}
	}
	keep("data_dir", n.DataDir != old.DataDir, func() { n.DataDir = old.DataDir })
	keep("count", n.Count != old.Count, func() { n.Count = old.Count })
	keep("listen", n.Listen != old.Listen, func() { n.Listen = old.Listen })
	keep("socks_base_port", n.SocksBasePort != old.SocksBasePort, func() { n.SocksBasePort = old.SocksBasePort })
	keep("http_base_port", n.HTTPBasePort != old.HTTPBasePort, func() { n.HTTPBasePort = old.HTTPBasePort })
	keep("pool.socks", n.Pool.Socks != old.Pool.Socks, func() { n.Pool.Socks = old.Pool.Socks })
	keep("pool.http", n.Pool.HTTP != old.Pool.HTTP, func() { n.Pool.HTTP = old.Pool.HTTP })
	keep("api.listen", n.API.Listen != old.API.Listen, func() { n.API.Listen = old.API.Listen })
	keep("api.pprof", n.API.Pprof != old.API.Pprof, func() { n.API.Pprof = old.API.Pprof })
	keep("api.tls", n.API.TLS != old.API.TLS, func() { n.API.TLS = old.API.TLS })
	if err := n.CheckExposure(); err != nil {
		return nil, nil, err
	}

	diff := func(name string, a, b any) {
		if !reflect.DeepEqual(a, b) {
			changed = append(changed, name)
		}
	}
	diff("log_level", old.LogLevel, n.LogLevel)
	diff("public_host", old.PublicHost, n.PublicHost)
	diff("memory_limit", old.MemoryLimit, n.MemoryLimit)
	diff("memory_trim", old.MemoryTrim, n.MemoryTrim)
	diff("gc_percent", old.GCPercent, n.GCPercent)
	diff("allow_open_proxy", old.AllowOpenProxy, n.AllowOpenProxy)
	diff("pool.strategy", old.Pool.Strategy, n.Pool.Strategy)
	diff("unique_ip", old.UniqueIP, n.UniqueIP)
	diff("proxy", old.Proxy, n.Proxy)
	diff("auth", old.Auth, n.Auth)
	diff("api.token", old.API.Token, n.API.Token)
	diff("warp", old.Warp, n.Warp)
	diff("health", old.Health, n.Health)
	diff("tunnel", old.Tunnel, n.Tunnel)

	p.cfgp.Store(&n)
	p.guard.Update(guardSettings(&n))
	if !reflect.DeepEqual(old.Tunnel, n.Tunnel) {
		wg.SetMaxWorkers(n.Tunnel.Workers)
		if p.ctx != nil && p.ctx.Err() == nil {
			p.goSafe("tunnel rebuild", p.rebuildAll)
		}
	}
	return changed, restart, nil
}

// SetEndpoints replaces the WireGuard endpoint list (tunnel.endpoints);
// tunnels move to it on their next rotation or rebuild.
func (p *Pool) SetEndpoints(eps []netip.AddrPort) {
	p.epMu.Lock()
	p.endpoints = eps
	p.epMu.Unlock()
}

// rebuildAll restarts every tunnel with the current settings, one at a time
// so the pool keeps serving.
func (p *Pool) rebuildAll() {
	p.rebuildMu.Lock()
	defer p.rebuildMu.Unlock()
	p.log.Info("tunnel settings changed; rebuilding the tunnels one by one")
	for _, s := range p.slots {
		a := s.account()
		if a == nil {
			continue
		}
		for !s.busy.CompareAndSwap(false, true) {
			if !p.sleep(500 * time.Millisecond) {
				return
			}
		}
		if fresh := p.store.Lookup(a.PrivateKey); fresh != nil {
			a = fresh
		}
		s.mu.Lock()
		s.rotations = 0
		s.mu.Unlock()
		err := p.startTunnel(s, a)
		s.busy.Store(false)
		if err != nil {
			p.log.Warn("tunnel rebuild failed", "slot", s.Index, "err", err)
		}
		if !p.sleep(300 * time.Millisecond) {
			return
		}
	}
	p.log.Info("all tunnels rebuilt")
}
