//go:build !windows

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

// The app's VPN end to end: a TUN file descriptor handed over the socket,
// a phone's traffic through it, a WireGuard tunnel of the pool and the fake
// edge behind it.
func TestVPNSocket(t *testing.T) {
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
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := p.Start(ctx); err != nil {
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

	sock := filepath.Join(dir, "vpn.sock")
	if err := serveVPN(ctx, sock, p, log); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(sock); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode: %v %v", fi, err)
	}

	// A packet socket pair stands in for the TUN device: one end goes to
	// the engine, the other carries the phone's packets.
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET, 0)
	if err != nil {
		t.Fatal(err)
	}
	phoneEnd := os.NewFile(uintptr(fds[1]), "phone")
	t.Cleanup(func() { phoneEnd.Close() })

	connect := func() *net.UnixConn {
		c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sock, Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := c.WriteMsgUnix([]byte("mtu=1400"), syscall.UnixRights(fds[0]), nil); err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(c).ReadString('\n')
		if err != nil || line != "ok\n" {
			t.Fatalf("engine answered %q, %v", line, err)
		}
		return c
	}
	ctl := connect()
	syscall.Close(fds[0]) // the engine has its own copy now

	phone, err := wg.NewVNet([]netip.Addr{netip.MustParseAddr("172.19.0.1")}, wg.StackOptions{MTU: 1400})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { phone.Close() })
	go func() { // phone -> TUN
		bufs, sizes := [][]byte{make([]byte, 2048)}, []int{0}
		for {
			if _, err := phone.Read(bufs, sizes, 0); err != nil {
				return
			}
			if _, err := phoneEnd.Write(bufs[0][:sizes[0]]); err != nil {
				return
			}
		}
	}()
	go func() { // TUN -> phone
		buf := make([]byte, 2048)
		for {
			n, err := phoneEnd.Read(buf)
			if err != nil {
				return
			}
			_, _ = phone.Write([][]byte{append([]byte(nil), buf[:n]...)}, 0)
		}
	}()

	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return phone.DialAddr(ctx, "tcp", netip.MustParseAddrPort(addr))
		},
	}}
	resp, err := client.Get("http://" + fakewarp.ServerIP + ":80/cdn-cgi/trace")
	if err != nil {
		t.Fatalf("request through the VPN: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "warp=on") {
		t.Fatalf("trace through the VPN = %q", body)
	}
	if v := p.Status().VPN; v == nil || v.RxBytes == 0 || v.TxBytes == 0 {
		t.Fatalf("status vpn = %+v", v)
	}

	// The app disconnects: the engine lets go of the device.
	ctl.Close()
	deadline = time.Now().Add(5 * time.Second)
	for p.Status().VPN != nil {
		if time.Now().After(deadline) {
			t.Fatal("VPN still reported after the app disconnected")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// The engine closed its copy of the device: the other end sees no peer.
	deadline = time.Now().Add(5 * time.Second)
	for {
		if _, err := phoneEnd.Write([]byte{0x45}); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("engine still holds the TUN device")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// A message without a descriptor is refused.
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("mtu=1500")); err != nil {
		t.Fatal(err)
	}
	line, _ := bufio.NewReader(c).ReadString('\n')
	if !strings.HasPrefix(line, "error:") {
		t.Fatalf("answer without a descriptor = %q", line)
	}
}
