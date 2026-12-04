package doctor

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

// fakeNTP answers SNTP requests with a clock that is off by skew.
func fakeNTP(t *testing.T, skew time.Duration) string {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 128)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 48 {
				continue
			}
			resp := make([]byte, 48)
			resp[0], resp[1] = 0x24, 2 // version 4, server; stratum 2
			put := func(b []byte, at time.Time) {
				at = at.Add(skew)
				binary.BigEndian.PutUint32(b[:4], uint32(at.Unix()+2208988800))
				binary.BigEndian.PutUint32(b[4:8], uint32(uint64(at.Nanosecond())<<32/1e9))
			}
			put(resp[32:40], time.Now())
			put(resp[40:48], time.Now())
			pc.WriteTo(resp, from)
		}
	}()
	return pc.LocalAddr().String()
}

func silentUDP(t *testing.T) string {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	return pc.LocalAddr().String()
}

func one(t *testing.T, rs []Result, check string) Result {
	t.Helper()
	for _, r := range rs {
		if r.Check == check {
			return r
		}
	}
	t.Fatalf("no %s result", check)
	return Result{}
}

func TestClock(t *testing.T) {
	ctx := context.Background()
	o := Options{Timeout: 2 * time.Second, NTPServer: fakeNTP(t, 0)}
	if r := checkClock(ctx, o); r.Level != OK || !strings.Contains(r.Detail, "NTP") {
		t.Fatalf("in sync: %+v", r)
	}
	o.NTPServer = fakeNTP(t, 10*time.Minute)
	if r := checkClock(ctx, o); r.Level != Fail || !strings.Contains(r.Detail, "behind") {
		// The server is 10 minutes ahead, so the local clock is behind.
		t.Fatalf("10 minutes off: %+v", r)
	}
	o.NTPServer = fakeNTP(t, -45*time.Second)
	if r := checkClock(ctx, o); r.Level != Warn || !strings.Contains(r.Detail, "ahead") {
		t.Fatalf("45s off: %+v", r)
	}
	// UDP 123 blocked: the HTTP Date header is used instead.
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", time.Now().Add(-2*time.Hour).UTC().Format(http.TimeFormat))
	}))
	defer web.Close()
	o.NTPServer, o.TimeURL, o.Timeout = silentUDP(t), web.URL, 1*time.Second
	if r := checkClock(ctx, o); r.Level != Fail || !strings.Contains(r.Detail, "HTTP Date") {
		t.Fatalf("HTTP fallback: %+v", r)
	}
}

func TestDNS(t *testing.T) {
	ip := func(s ...string) func(context.Context, string) ([]netip.Addr, error) {
		return func(context.Context, string) ([]netip.Addr, error) {
			var out []netip.Addr
			for _, a := range s {
				out = append(out, netip.MustParseAddr(a))
			}
			return out, nil
		}
	}
	fail := func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("timeout") }
	o := Options{Timeout: time.Second, DNSNames: DefaultDNSNames}
	o.LookupSystem, o.LookupBootstrap = ip("162.159.137.105"), ip("162.159.137.105")
	if r := checkDNS(context.Background(), o); r.Level != OK {
		t.Fatalf("normal: %+v", r)
	}
	o.LookupSystem = ip("10.10.34.36")
	if r := checkDNS(context.Background(), o); r.Level != Fail || !strings.Contains(r.Detail, "hijacked") {
		t.Fatalf("hijack: %+v", r)
	}
	o.LookupSystem = fail
	if r := checkDNS(context.Background(), o); r.Level != Warn {
		t.Fatalf("broken system resolver: %+v", r)
	}
	o.LookupBootstrap = fail
	if r := checkDNS(context.Background(), o); r.Level != Fail {
		t.Fatalf("no DNS at all: %+v", r)
	}
}

func TestTunnelChecks(t *testing.T) {
	edge, err := fakewarp.Start(1)
	if err != nil {
		t.Fatal(err)
	}
	defer edge.Close()
	mq, err := fakewarp.StartMasque(0)
	if err != nil {
		t.Fatal(err)
	}
	defer mq.Close()
	store, _ := warp.OpenStore(t.TempDir())
	store.Add(edge.Accounts...)
	cfg := config.Default()
	o := Options{Config: cfg, Store: store, Timeout: 2 * time.Second,
		WGEndpoints: []string{edge.Endpoint(), silentUDP(t)}, MasqueEndpoints: []string{mq.Endpoint()}}
	ctx := context.Background()
	r := checkWireGuard(ctx, o)
	if r.Level != Warn || !strings.Contains(r.Detail, edge.Endpoint()) || !strings.Contains(r.Detail, "no answer") {
		t.Fatalf("one of two endpoints answers: %+v", r)
	}
	o.WGEndpoints = []string{silentUDP(t)}
	if r := checkWireGuard(ctx, o); r.Level != Fail || !strings.Contains(r.Hint, "masque") {
		t.Fatalf("UDP blocked: %+v", r)
	}
	if r := checkMASQUE(ctx, o); r.Level != OK || !strings.Contains(r.Detail, mq.Endpoint()) {
		t.Fatalf("QUIC reachable: %+v", r)
	}
	o.MasqueEndpoints = []string{silentUDP(t)}
	if r := checkMASQUE(ctx, o); r.Level != Warn {
		t.Fatalf("QUIC blocked with WireGuard transport is only a warning: %+v", r)
	}
	cfg.Tunnel.Transport = config.TransportMASQUE
	if r := checkMASQUE(ctx, o); r.Level != Fail {
		t.Fatalf("QUIC blocked with MASQUE transport: %+v", r)
	}
	o.Store = nil
	if r := checkWireGuard(ctx, o); r.Level != Skip {
		t.Fatalf("no account: %+v", r)
	}
}

func TestAPIAndService(t *testing.T) {
	api, err := fakewarp.StartAPI(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer api.Close()
	c := warp.NewClient(nil)
	c.BaseURL = api.URL
	o := Options{API: c, Timeout: 2 * time.Second}
	if r := checkAPI(context.Background(), o); r.Level != OK {
		t.Fatalf("API up: %+v", r)
	}
	dead := warp.NewClient(nil)
	dead.BaseURL = "http://" + silentTCP(t)
	o.API = dead
	if r := checkAPI(context.Background(), o); r.Level != Fail {
		t.Fatalf("API down: %+v", r)
	}
	o.ServiceStatus = func(context.Context) (*Service, error) {
		return &Service{Healthy: 3, Count: 4, Transport: "masque", Uptime: "1h"}, nil
	}
	if r := checkService(context.Background(), o); r.Level != Warn || !strings.Contains(r.Detail, "3/4") {
		t.Fatalf("service: %+v", r)
	}
	o.ServiceStatus = func(context.Context) (*Service, error) { return nil, errors.New("connection refused") }
	if r := checkService(context.Background(), o); r.Level != Skip {
		t.Fatalf("service down: %+v", r)
	}
}

func silentTCP(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close() // nothing listens: connection refused
	return addr
}

func TestConfigAndAccounts(t *testing.T) {
	cfg := config.Default()
	cfg.Listen = "0.0.0.0"
	o := Options{Config: cfg, ConfigPath: "/etc/lightwarp/config.yaml"}
	if r := checkConfig(context.Background(), o); r.Level != Fail || r.Hint == "" {
		t.Fatalf("open proxy: %+v", r)
	}
	cfg.AllowOpenProxy = true
	if r := checkConfig(context.Background(), o); r.Level != Warn {
		t.Fatalf("allowed open proxy: %+v", r)
	}
	store, _ := warp.OpenStore(t.TempDir())
	k, _ := warp.NewPrivateKey()
	store.Add(&warp.Account{ID: "good", PrivateKey: k, AddressV4: "172.16.0.2"})
	k2, _ := warp.NewPrivateKey()
	store.Add(&warp.Account{ID: "bad", PrivateKey: k2}) // no address
	o.Store = store
	if r := checkAccounts(context.Background(), o); r.Level != Warn || !strings.Contains(r.Detail, "1 broken") {
		t.Fatalf("accounts: %+v", r)
	}
}

// Run puts the checks in a fixed order and Failed sees a failure.
func TestRunOrder(t *testing.T) {
	cfg := config.Default()
	rs := Run(context.Background(), Options{Config: cfg, Timeout: 300 * time.Millisecond, NTPServer: silentUDP(t), TimeURL: "http://" + silentTCP(t)})
	want := []string{"config", "accounts", "clock", "dns", "udp/wireguard", "quic/masque", "udp buffers", "warp api", "service"}
	for i, w := range want {
		if rs[i].Check != w {
			t.Fatalf("result %d is %s, want %s", i, rs[i].Check, w)
		}
	}
	if Failed(rs) {
		t.Fatalf("nothing should fail when checks are skipped: %+v", rs)
	}
}

// Small kernel UDP buffer limits are reported with the sysctl that fixes them.
func TestUDPBuffers(t *testing.T) {
	limits := func(r, s int, ok bool) Options {
		return Options{BufferLimits: func() (int, int, bool) { return r, s, ok }}
	}
	r := checkUDPBuffers(context.Background(), limits(212992, 212992, true))
	if r.Level != Warn || !strings.Contains(r.Detail, "rmem_max 208 KiB") ||
		!strings.Contains(r.Hint, "net.core.rmem_max=4194304 net.core.wmem_max=4194304") {
		t.Fatalf("stock limits: %+v", r)
	}
	if r := checkUDPBuffers(context.Background(), limits(4<<20, 212992, true)); r.Level != Warn {
		t.Fatalf("small send limit: %+v", r)
	}
	r = checkUDPBuffers(context.Background(), limits(4<<20, 7500000, true))
	if r.Level != OK || r.Detail != "net.core.rmem_max 4 MiB, wmem_max 7.2 MiB" {
		t.Fatalf("raised limits: %+v", r)
	}
	if r := checkUDPBuffers(context.Background(), limits(0, 0, false)); r.Level != Skip {
		t.Fatalf("unknown limits: %+v", r)
	}
}
