package pool

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

func freePortBase(t *testing.T, n int) int {
	t.Helper()
	for base := 42000 + os.Getpid()%2000; base < 60000; base += n + 7 {
		ok := true
		var lns []net.Listener
		for i := 0; i < n; i++ {
			ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(base+i))
			if err != nil {
				ok = false
				break
			}
			lns = append(lns, ln)
		}
		for _, ln := range lns {
			ln.Close()
		}
		if ok {
			return base
		}
	}
	t.Fatal("no free port range")
	return 0
}

func startPool(t *testing.T, n int, strategy string, opts ...func(*config.Config)) (*Pool, *fakewarp.Server) {
	t.Helper()
	srv, err := fakewarp.Start(n)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	store, err := warp.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Add(srv.Accounts...); err != nil {
		t.Fatal(err)
	}
	base := freePortBase(t, 2*n+2)
	cfg := config.Default()
	cfg.Count = n
	cfg.SocksBasePort = base
	cfg.HTTPBasePort = base + n
	cfg.Pool.Socks = "127.0.0.1:" + strconv.Itoa(base+2*n)
	cfg.Pool.HTTP = "127.0.0.1:" + strconv.Itoa(base+2*n+1)
	cfg.Pool.Strategy = strategy
	cfg.Warp.AutoRegister = false
	cfg.Tunnel.Endpoints = []string{srv.Endpoint()}
	cfg.Tunnel.Noise.Count = 2
	cfg.Health.URL = srv.TraceURL()
	cfg.Health.Interval = 5 * time.Second
	for _, o := range opts {
		o(cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	ep, _ := netutil.ResolveAddrPort(context.Background(), srv.Endpoint(), false)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	p, err := New(cfg, store, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	p.endpoints = append(p.endpoints, ep)
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if p.Status().Healthy == n {
			return p, srv
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("pool never became healthy: %+v", p.Status())
	return nil, nil
}

func get(t *testing.T, hc *http.Client, u string) string {
	t.Helper()
	resp, err := hc.Get(u)
	if err != nil {
		t.Fatalf("GET %s: %v", u, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func socksClient(t *testing.T, addr string) *http.Client {
	d, err := xproxy.SOCKS5("tcp", addr, nil, xproxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Transport: &http.Transport{DialContext: d.(xproxy.ContextDialer).DialContext, DisableKeepAlives: true}, Timeout: 10 * time.Second}
}

func TestPoolEndToEnd(t *testing.T) {
	const n = 3
	p, srv := startPool(t, n, "round_robin")
	who := "http://" + fakewarp.ServerIP + "/whoami"

	st := p.Status()
	for i, s := range st.Slots {
		if s.ExitIP != srv.Accounts[i].AddressV4 || s.Colo != "TST" {
			t.Fatalf("slot %d status %+v", i+1, s)
		}
	}

	// Each per-tunnel SOCKS5 port leaves through its own account.
	for i, s := range p.Slots() {
		if got := get(t, socksClient(t, s.SocksAddr), who); got != srv.Accounts[i].AddressV4 {
			t.Fatalf("slot %d exit %q want %q", i+1, got, srv.Accounts[i].AddressV4)
		}
		pu, _ := url.Parse("http://" + s.HTTPAddr)
		hc := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}, Timeout: 10 * time.Second}
		if got := get(t, hc, who); got != srv.Accounts[i].AddressV4 {
			t.Fatalf("slot %d http exit %q", i+1, got)
		}
	}

	// The shared port rotates over all tunnels.
	seen := map[string]int{}
	hc := socksClient(t, p.conf().Pool.Socks)
	for i := 0; i < 3*n; i++ {
		seen[get(t, hc, who)]++
	}
	if len(seen) != n {
		t.Fatalf("round robin used %d tunnels: %v", len(seen), seen)
	}

	// Bulk transfer through the pool HTTP port.
	pu, _ := url.Parse("http://" + p.conf().Pool.HTTP)
	big := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}, Timeout: 20 * time.Second}
	if got := get(t, big, "http://"+fakewarp.ServerIP+"/blob"); len(got) != 2<<20 {
		t.Fatalf("blob size %d", len(got))
	}

	// Manual endpoint rotation needs a second endpoint.
	if err := p.Rotate(1); err == nil {
		t.Fatal("rotate with a single endpoint should fail")
	}
	if err := p.Check(2); err != nil {
		t.Fatal(err)
	}
}

func TestPoolStickyAndFailover(t *testing.T) {
	const n = 3
	p, srv := startPool(t, n, "sticky")
	who := "http://" + fakewarp.ServerIP + "/whoami"
	hc := socksClient(t, p.conf().Pool.Socks)
	first := get(t, hc, who)
	for i := 0; i < 4; i++ {
		if got := get(t, hc, who); got != first {
			t.Fatalf("sticky changed %q -> %q", first, got)
		}
	}
	// Take the sticky tunnel out of the pool: traffic must move elsewhere.
	for i, a := range srv.Accounts {
		if a.AddressV4 == first {
			s := p.Slots()[i]
			s.mu.Lock()
			s.healthy = false
			s.mu.Unlock()
		}
	}
	if got := get(t, hc, who); got == first {
		t.Fatalf("unhealthy tunnel still used")
	}
}

func TestPoolMarksDeadTunnels(t *testing.T) {
	p, srv := startPool(t, 2, "round_robin")
	p.conf().Health.Timeout = 700 * time.Millisecond
	p.conf().Health.FailThreshold = 1
	srv.Close() // the edge disappears
	p.CheckAll()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if st := p.Status(); st.Healthy == 0 {
			// Recovery (rebuild) must not wedge the pool; the slots keep a tunnel.
			time.Sleep(500 * time.Millisecond)
			for _, s := range p.Status().Slots {
				if s.State != StateUp && s.State != StateStarting {
					t.Fatalf("slot %d state %s", s.Index, s.State)
				}
			}
			if s := p.pick(nil, nil); s == nil {
				t.Fatal("pool should still offer best-effort tunnels")
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("tunnels never marked unhealthy: %+v", p.Status())
}
