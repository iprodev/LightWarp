package pool

import (
	"context"
	"io"
	"log/slog"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func socksGet(t *testing.T, proxyAddr, url string) (string, error) {
	t.Helper()
	hc := socksClient(t, proxyAddr)
	resp, err := hc.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// Tunnels run over MASQUE: per-tunnel and rotating ports carry traffic and
// the status shows the transport.
func TestMasquePoolEndToEnd(t *testing.T) {
	mq, err := fakewarp.StartMasque(3)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mq.Close)
	store, _ := warp.OpenStore(t.TempDir())
	store.Add(mq.Accounts...)
	cfg := config.Default()
	cfg.Count = 3
	cfg.SocksBasePort = freePortBase(t, 4)
	cfg.Pool.Socks = "127.0.0.1:" + strconv.Itoa(cfg.SocksBasePort+3)
	cfg.Pool.HTTP, cfg.API.Listen = "", ""
	cfg.Warp.AutoRegister = false
	cfg.Tunnel.Transport = config.TransportMASQUE
	cfg.Tunnel.Masque.Endpoints = []string{mq.Endpoint()}
	cfg.Health.URL = mq.TraceURL()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	p, err := New(cfg, store, nil, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	st := waitFor(t, p, "3 healthy MASQUE tunnels", 20*time.Second, func(st Status) bool { return st.Healthy == 3 })
	for _, s := range st.Slots {
		if s.Transport != config.TransportMASQUE || s.Endpoint != mq.Endpoint() {
			t.Fatalf("slot %d: transport %q endpoint %q", s.Index, s.Transport, s.Endpoint)
		}
	}
	if st.Transport != config.TransportMASQUE {
		t.Fatalf("pool transport %q", st.Transport)
	}
	body, err := socksGet(t, "127.0.0.1:"+strconv.Itoa(cfg.SocksBasePort), "http://"+fakewarp.ServerIP+"/whoami")
	if err != nil || body != mq.Accounts[0].AddressV4 {
		t.Fatalf("slot 1 whoami = %q, %v", body, err)
	}
	seen := map[string]bool{}
	for i := 0; i < 6; i++ {
		b, err := socksGet(t, cfg.Pool.Socks, "http://"+fakewarp.ServerIP+"/whoami")
		if err != nil {
			t.Fatal(err)
		}
		seen[b] = true
	}
	if len(seen) != 3 {
		t.Fatalf("rotating port used %v", seen)
	}
	// A dropped QUIC connection heals by itself.
	mq.DropAll()
	time.Sleep(300 * time.Millisecond)
	deadline := time.Now().Add(15 * time.Second)
	for {
		if b, err := socksGet(t, "127.0.0.1:"+strconv.Itoa(cfg.SocksBasePort), "http://"+fakewarp.ServerIP+"/whoami"); err == nil && b == mq.Accounts[0].AddressV4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("tunnel did not reconnect")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// Switching tunnel.transport on reload enrolls the accounts' keys through
// the API and rebuilds the tunnels, in both directions.
func TestTransportSwitchOnReload(t *testing.T) {
	edge, err := fakewarp.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(edge.Close)
	mq, err := fakewarp.StartMasque(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mq.Close)
	api, err := fakewarp.StartAPI(edge, mq)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(api.Close)
	useAPI(t, api)
	store, _ := warp.OpenStore(t.TempDir())
	for i := 0; i < 2; i++ {
		a, err := warp.NewClient(nil).Register(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		store.Add(a)
	}
	cfg := config.Default()
	cfg.Count = 2
	cfg.SocksBasePort = freePortBase(t, 2)
	cfg.Pool.Socks, cfg.Pool.HTTP, cfg.API.Listen = "", "", ""
	cfg.Warp.AutoRegister = false
	cfg.Tunnel.Endpoints = []string{edge.Endpoint()}
	cfg.Tunnel.Masque.Endpoints = []string{mq.Endpoint()}
	cfg.Health.URL = edge.TraceURL()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	p := startWith(t, cfg, store, edge.Endpoint())
	transports := func(want string) func(Status) bool {
		return func(st Status) bool {
			if st.Healthy != 2 {
				return false
			}
			for _, s := range st.Slots {
				if s.Transport != want {
					return false
				}
			}
			return true
		}
	}
	waitFor(t, p, "WireGuard tunnels", 15*time.Second, transports(config.TransportWireGuard))

	next := *p.conf()
	next.Tunnel.Transport = config.TransportMASQUE
	changed, restart, err := p.Reload(&next)
	if err != nil || len(restart) != 0 || !contains(changed, "tunnel") {
		t.Fatalf("reload: changed=%v restart=%v err=%v", changed, restart, err)
	}
	waitFor(t, p, "MASQUE tunnels", 30*time.Second, transports(config.TransportMASQUE))
	if api.Enrollments.Load() != 2 || mq.Connects.Load() < 2 {
		t.Fatalf("enrollments=%d connects=%d", api.Enrollments.Load(), mq.Connects.Load())
	}
	for _, a := range store.Active() {
		if !a.MasqueReady() {
			t.Fatalf("account %s was not saved with its MASQUE key", a.Short())
		}
	}
	back := *p.conf()
	back.Tunnel.Transport = config.TransportWireGuard
	if _, _, err := p.Reload(&back); err != nil {
		t.Fatal(err)
	}
	waitFor(t, p, "WireGuard tunnels again", 30*time.Second, transports(config.TransportWireGuard))
	if api.Enrollments.Load() != 4 {
		t.Fatalf("enrollments=%d", api.Enrollments.Load())
	}
	body, err := socksGet(t, "127.0.0.1:"+strconv.Itoa(cfg.SocksBasePort), "http://"+fakewarp.ServerIP+"/whoami")
	if err != nil || body == "" {
		t.Fatalf("traffic after switching back: %q %v", body, err)
	}
}

// startWith starts a pool on an existing store and endpoint.
func startWith(t *testing.T, cfg *config.Config, store *warp.Store, endpoint string) *Pool {
	t.Helper()
	ep, err := netutil.ResolveAddrPort(context.Background(), endpoint, false)
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(cfg, store, []netip.AddrPort{ep}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}
