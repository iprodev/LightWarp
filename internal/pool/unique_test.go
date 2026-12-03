package pool

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

// startUniquePool runs `count` tunnels from `total` free accounts (the rest
// are spares) against the fake edge, which reports exitIPs[i] for account i.
func startUniquePool(t *testing.T, count int, exitIPs []string, enabled bool, attempts int) (*Pool, *fakewarp.Server) {
	return startUniquePoolWith(t, count, exitIPs, enabled, attempts, 1, nil)
}

// startUniquePoolWith also lets the test use several endpoint addresses for
// the fake edge (127.0.0.1, 127.0.0.2, ...) and capture logs.
func startUniquePoolWith(t *testing.T, count int, exitIPs []string, enabled bool, attempts, endpoints int, log *slog.Logger) (*Pool, *fakewarp.Server) {
	t.Helper()
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	srv, err := fakewarp.Start(len(exitIPs))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	for i, a := range srv.Accounts {
		a.Source, a.AccountType = "registered", "free" // replaceable
		srv.SetExitIP(a.AddressV4, exitIPs[i])
	}
	store, err := warp.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.Add(srv.Accounts...)

	cfg := config.Default()
	cfg.Count = count
	cfg.SocksBasePort = freePortBase(t, count+1)
	cfg.Pool.Socks = "127.0.0.1:" + strconv.Itoa(cfg.SocksBasePort+count)
	cfg.Pool.HTTP, cfg.API.Listen = "", ""
	cfg.Warp.AutoRegister = false // spares only, no Cloudflare
	cfg.Health.URL = srv.TraceURL()
	cfg.Health.Interval = time.Hour // checks only on start and after changes
	cfg.UniqueIP.Enabled = enabled
	cfg.UniqueIP.Attempts = attempts
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	p, err := New(cfg, store, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= endpoints; i++ {
		ep, _ := netutil.ResolveAddrPort(context.Background(), "127.0.0."+strconv.Itoa(i)+":"+strconv.Itoa(int(srv.Port)), false)
		p.endpoints = append(p.endpoints, ep)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p, srv
}

func waitFor(t *testing.T, p *Pool, what string, timeout time.Duration, cond func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var st Status
	for time.Now().Before(deadline) {
		st = p.Status()
		if cond(st) {
			return st
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s: unique=%d healthy=%d slots=%+v", what, st.UniqueIPs, st.Healthy, st.Slots)
	return st
}

// Two tunnels end up with the same exit IP: the one that got it later is
// moved to a spare account with a different IP; the older one keeps it.
func TestUniqueIPChangesTheNewerDuplicate(t *testing.T) {
	ips := []string{"203.0.113.1", "203.0.113.2", "203.0.113.3", "203.0.113.4", "203.0.113.5"}
	p, srv := startUniquePool(t, 3, ips, true, 4)
	waitFor(t, p, "3 unique tunnels", 10*time.Second, func(st Status) bool { return st.Healthy == 3 && st.UniqueIPs == 3 })
	slot1Acct := p.slots[0].account().PrivateKey
	slot2Acct := p.slots[1].account().PrivateKey

	// Cloudflare now gives tunnel 2 the same exit IP as tunnel 1.
	srv.SetExitIP(srv.Accounts[1].AddressV4, "203.0.113.1")
	if err := p.Check(2); err != nil {
		t.Fatal(err)
	}

	st := waitFor(t, p, "duplicate resolved", 15*time.Second, func(st Status) bool {
		return st.Healthy == 3 && st.UniqueIPs == 3 && p.slots[1].account().PrivateKey != slot2Acct
	})
	if p.slots[0].account().PrivateKey != slot1Acct || st.Slots[0].ExitIP != "203.0.113.1" {
		t.Fatalf("tunnel 1 had the IP first and must keep it: %+v", st.Slots[0])
	}
	if got := st.Slots[1].ExitIP; got != "203.0.113.4" {
		t.Fatalf("tunnel 2 should now use the spare account's IP, got %s", got)
	}
	for _, s := range st.Slots {
		if s.DuplicateIP {
			t.Fatalf("slot %d still flagged duplicate", s.Index)
		}
	}
}

// When every account gets the same IP, LightWarp stops after `attempts`
// changes per tunnel instead of churning through accounts forever.
func TestUniqueIPGivesUpAfterAttempts(t *testing.T) {
	same := "198.51.100.9"
	p, _ := startUniquePool(t, 2, []string{same, same, same, same}, true, 2)
	gaveUp := func() *Slot {
		for _, s := range p.slots {
			s.mu.RLock()
			g := time.Now().Before(s.ipGiveUpUntil)
			s.mu.RUnlock()
			if g {
				return s
			}
		}
		return nil
	}
	waitFor(t, p, "give-up", 20*time.Second, func(st Status) bool { return gaveUp() != nil && st.Healthy == 2 })
	dup := gaveUp()
	accts := []warp.Key{p.slots[0].account().PrivateKey, p.slots[1].account().PrivateKey}
	time.Sleep(2 * time.Second)
	for i, s := range p.slots {
		if s.account().PrivateKey != accts[i] {
			t.Fatalf("tunnel %d kept changing after giving up", s.Index)
		}
	}
	st := p.Status()
	if st.UniqueIPs != 1 || !st.Slots[dup.Index-1].DuplicateIP || st.Slots[2-dup.Index].DuplicateIP {
		t.Fatalf("duplicate should stay visible on tunnel %d only: %+v", dup.Index, st.Slots)
	}
}

// With the option off nothing is changed, but status still shows duplicates.
func TestUniqueIPDisabledOnlyReports(t *testing.T) {
	ips := []string{"192.0.2.7", "192.0.2.7", "192.0.2.8"}
	p, _ := startUniquePool(t, 2, ips, false, 4)
	st := waitFor(t, p, "2 healthy", 10*time.Second, func(st Status) bool { return st.Healthy == 2 })
	acct := p.slots[1].account().PrivateKey
	time.Sleep(2 * time.Second)
	st = p.Status()
	if p.slots[1].account().PrivateKey != acct {
		t.Fatal("account changed although unique_ip is off")
	}
	dups := 0
	for _, s := range st.Slots {
		if s.DuplicateIP {
			dups++
		}
	}
	if st.UniqueIPs != 1 || dups != 1 {
		t.Fatalf("want 1 unique IP and 1 flagged duplicate, got %d and %d", st.UniqueIPs, dups)
	}
}

// methodLog records the "method" of every exit IP change.
type methodLog struct {
	mu      sync.Mutex
	methods []string
}

func (m *methodLog) Enabled(context.Context, slog.Level) bool { return true }
func (m *methodLog) WithAttrs([]slog.Attr) slog.Handler       { return m }
func (m *methodLog) WithGroup(string) slog.Handler            { return m }
func (m *methodLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message != "exit IP already used by another tunnel, changing it" {
		return nil
	}
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "method" {
			m.mu.Lock()
			m.methods = append(m.methods, a.Value.String())
			m.mu.Unlock()
		}
		return true
	})
	return nil
}

// A new endpoint is tried twice before an account is given up.
func TestUniqueIPTriesEndpointsFirst(t *testing.T) {
	ml := &methodLog{}
	// Exit IPs follow the account, so endpoint changes cannot help here.
	ips := []string{"203.0.113.1", "203.0.113.1", "203.0.113.7"}
	p, _ := startUniquePoolWith(t, 2, ips, true, 4, 3, slog.New(ml))
	waitFor(t, p, "duplicate resolved", 20*time.Second, func(st Status) bool { return st.Healthy == 2 && st.UniqueIPs == 2 })
	ml.mu.Lock()
	defer ml.mu.Unlock()
	want := []string{"new endpoint", "new endpoint", "new account"}
	if len(ml.methods) != len(want) {
		t.Fatalf("methods %v, want %v", ml.methods, want)
	}
	for i := range want {
		if ml.methods[i] != want[i] {
			t.Fatalf("methods %v, want %v", ml.methods, want)
		}
	}
}
