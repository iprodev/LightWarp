package pool

import (
	"net/netip"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
)

// Fix #9: when a tunnel dies between health checks, clients of the rotating
// port are moved to another tunnel, and repeated failures trigger an
// immediate health check instead of waiting for the next interval.
func TestRotatingPortFailover(t *testing.T) {
	p, _ := startPool(t, 3, "round_robin", func(c *config.Config) {
		c.Health.Interval = time.Hour // only the passive check may run
		c.Health.Timeout = time.Second
		c.Health.FailThreshold = 1
	})
	p.failoverAfter = 700 * time.Millisecond

	// Kill tunnel 1 silently: it still looks healthy to the pool.
	dead := p.slots[0]
	if err := dead.tunnel().SetEndpoint(netip.MustParseAddrPort("127.0.0.1:9")); err != nil {
		t.Fatal(err)
	}
	brokeAt := time.Now()

	hc := socksClient(t, p.conf().Pool.Socks)
	who := "http://" + fakewarp.ServerIP + "/whoami"
	for i := 0; i < 9; i++ {
		resp, err := hc.Get(who)
		if err != nil {
			t.Fatalf("request %d failed despite failover: %v", i, err)
		}
		resp.Body.Close()
	}
	if p.failovers.Load() == 0 {
		t.Fatal("no failover happened")
	}

	// Three failed dials on tunnel 1 must have triggered a health check.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		dead.mu.RLock()
		checked := dead.lastCheck.After(brokeAt)
		dead.mu.RUnlock()
		if checked {
			t.Logf("failovers=%d, passive check ran %v after the break", p.failovers.Load(), time.Since(brokeAt).Round(time.Millisecond))
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("dead tunnel was not checked before the next interval")
}

func TestTunnelSuspectClassification(t *testing.T) {
	p, _ := startPool(t, 1, "round_robin")
	s := p.slots[0]
	hc := socksClient(t, s.SocksAddr)
	// A refused connection proves the tunnel works: no suspicion.
	if resp, err := hc.Get("http://" + fakewarp.ServerIP + ":81/"); err == nil {
		resp.Body.Close()
	}
	if n := s.dialFails.Load(); n != 0 {
		t.Fatalf("refused dial counted as tunnel failure (%d)", n)
	}
}
