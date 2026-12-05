//go:build linux && !android

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/sysvpn"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/tun"
	"github.com/iprodev/LightWarp/internal/warp"
)

// The desktop VPN for real: a TUN device of the kernel, a route into it and
// an ordinary HTTP request of this host that comes out of a WireGuard
// tunnel of the pool at the fake edge. Only the edge's address inside the
// tunnel is routed, so the host's own traffic is untouched.
func TestSystemVPN(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	if _, err := os.Stat("/dev/net/tun"); err != nil {
		t.Skip("no /dev/net/tun")
	}
	if _, err := exec.LookPath("ip"); err != nil {
		t.Skip("no ip command")
	}
	edge, err := fakewarp.Start(1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(edge.Close)
	dir := t.TempDir()
	store, err := warp.OpenStore(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Add(edge.Accounts...); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(fmt.Appendf(nil, `
data_dir: %s
count: 1
socks_base_port: %d
pool: {socks: "", http: ""}
warp: {auto_register: false}
tunnel: {endpoints: [%q]}
health: {url: %s}
`, filepath.Join(dir, "data"), freePort(t), edge.Endpoint(), edge.TraceURL()))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	p, err := pool.New(cfg, store, []netip.AddrPort{netip.MustParseAddrPort(edge.Endpoint())}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	deadline := time.Now().Add(15 * time.Second)
	for p.Status().Healthy != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("tunnel not healthy: %+v", p.Status().Slots)
		}
		time.Sleep(50 * time.Millisecond)
	}

	vpn, err := sysvpn.Up(sysvpn.Options{
		StateDir: dir, Log: log, KeepDNS: true,
		Routes: []netip.Prefix{netip.MustParsePrefix(fakewarp.ServerIP + "/32")},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := tun.Start(vpn.Device, tun.Options{Pick: p.Picker(), Idle: p.IdleTimeout, Log: log})
	if err != nil {
		vpn.Close()
		t.Fatal(err)
	}
	route, _ := exec.Command("ip", "route", "get", fakewarp.ServerIP).CombinedOutput()
	if !strings.Contains(string(route), "dev "+vpn.Name) {
		t.Fatalf("route to the edge: %s", route)
	}

	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Get("http://" + fakewarp.ServerIP + "/cdn-cgi/trace")
	if err != nil {
		t.Fatalf("request through the system VPN: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "warp=on") {
		t.Fatalf("trace = %q", body)
	}
	if s := st.Stats(); s.RxBytes == 0 || s.TxBytes == 0 {
		t.Fatalf("VPN counters = %+v", s)
	}

	_ = st.Close()
	_ = vpn.Close()
	if out, _ := exec.Command("ip", "link", "show", vpn.Name).CombinedOutput(); !strings.Contains(string(out), "does not exist") {
		t.Fatalf("device left behind: %s", out)
	}
	if out, _ := exec.Command("ip", "route", "get", fakewarp.ServerIP).CombinedOutput(); strings.Contains(string(out), vpn.Name) {
		t.Fatalf("route left behind: %s", out)
	}
}
