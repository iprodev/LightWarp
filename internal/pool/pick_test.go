package pool

import (
	"net"
	"testing"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/wg"
)

func fakeSlots(n int) []*Slot {
	var out []*Slot
	for i := 1; i <= n; i++ {
		out = append(out, &Slot{Index: i, tun: &wg.Tunnel{}, healthy: true})
	}
	return out
}

// Fix #4: the round-robin counter must not go negative on 32-bit builds
// (armv7, mips, 386) after 2^31 connections. CI also runs this with GOARCH=386.
func TestRoundRobinCounterWrap(t *testing.T) {
	p := testPool(config.Default(), fakeSlots(3))
	for _, start := range []uint64{1<<31 - 2, 1<<32 - 2, 1<<63 - 1, ^uint64(0) - 1} {
		p.rr.Store(start)
		seen := map[int]bool{}
		for i := 0; i < 6; i++ {
			s := p.pick(nil, nil)
			if s == nil {
				t.Fatalf("nil slot at counter %d", start)
			}
			seen[s.Index] = true
		}
		if len(seen) != 3 {
			t.Fatalf("counter %d: rotation used %v", start, seen)
		}
	}
}

func TestPickStrategies(t *testing.T) {
	for _, strat := range []string{"random", "least_conn", "sticky"} {
		cfg := config.Default()
		cfg.Pool.Strategy = strat
		p := testPool(cfg, fakeSlots(4))
		client := &net.TCPAddr{IP: net.IPv4(10, 0, 0, 7), Port: 1234}
		first := p.pick(client, nil)
		if first == nil {
			t.Fatalf("%s: nil", strat)
		}
		if strat == "sticky" && p.pick(client, nil) != first {
			t.Fatal("sticky changed slot")
		}
	}
}

// testPool is a Pool without tunnels, for picking tests.
func testPool(cfg *config.Config, slots []*Slot) *Pool {
	p := &Pool{slots: slots}
	p.cfgp.Store(cfg)
	return p
}
