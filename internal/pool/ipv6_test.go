package pool

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

// Fix #10: IPv6-only hosts must try IPv6 endpoints first.
func TestEndpointOrderByHostFamily(t *testing.T) {
	a := &warp.Account{Endpoint: "162.159.192.7:2408", EndpointV6: "[2606:4700:d0::a29f:c007]:2408"}
	p := &Pool{hostV4: true, hostV6: true}
	if c := p.candidateEndpoints(a, config.TransportWireGuard); c[0] != a.Endpoint || !contains(c, a.EndpointV6) {
		t.Fatalf("dual-stack order: %v", c)
	}
	p = &Pool{hostV4: false, hostV6: true}
	c := p.candidateEndpoints(a, config.TransportWireGuard)
	if c[0] != a.EndpointV6 {
		t.Fatalf("IPv6-only must start with the account's IPv6 endpoint: %v", c)
	}
	for i, e := range c {
		if !strings.HasPrefix(e, "[") && i < len(FallbackEndpointsV6)+1 {
			t.Fatalf("IPv4 endpoint %s before IPv6 ones: %v", e, c)
		}
	}
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// End to end: with IPv4 "unavailable", the tunnel comes up over the
// account's IPv6 endpoint although its IPv4 endpoint is dead.
func TestTunnelOverIPv6Endpoint(t *testing.T) {
	if l, err := net.ListenPacket("udp6", "[::1]:0"); err != nil {
		t.Skip("no IPv6 loopback")
	} else {
		l.Close()
	}
	srv, err := fakewarp.Start(1)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	a := srv.Accounts[0]
	a.Endpoint = "127.0.0.1:9" // dead
	a.EndpointV6 = "[::1]:" + strconv.Itoa(int(srv.Port))
	store, _ := warp.OpenStore(t.TempDir())
	store.Add(a)

	cfg := config.Default()
	cfg.Count = 1
	cfg.SocksBasePort = freePortBase(t, 1)
	cfg.Pool.Socks, cfg.Pool.HTTP, cfg.API.Listen = "", "", ""
	cfg.Warp.AutoRegister = false
	cfg.Health.URL = srv.TraceURL()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	p, err := New(cfg, store, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	p.hostV4, p.hostV6 = false, true
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if st := p.Status(); st.Healthy == 1 {
			if ep := st.Slots[0].Endpoint; !strings.HasPrefix(ep, "[::1]") {
				t.Fatalf("tunnel uses %s", ep)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("tunnel over IPv6 endpoint never became healthy: %+v", p.Status().Slots[0])
}
