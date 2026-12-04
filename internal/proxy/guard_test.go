package proxy

import (
	"bufio"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// publicGuard treats every client, loopback included, as a public address so
// per-IP limits and bans can be tested on 127.0.0.1.
func publicGuard(s Settings) *Guard {
	g := NewGuard(s)
	g.trusted = func(netip.Addr) bool { return false }
	return g
}

// Fix #1: a client cannot make the HTTP proxy buffer an endless header. It
// gets 431 after MaxHeaderBytes, before authentication, and the proxy's
// memory stays flat.
func TestHTTPHeaderLimit(t *testing.T) {
	g := NewGuard(Settings{Auth: Auth{Username: "u", Password: "p"}})
	addr := listen(t, &HTTP{Pick: picker(), Log: testLog, Guard: g})

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sent := make(chan int64, 1)
	go func() {
		var n int64
		w := bufio.NewWriter(c)
		w.WriteString("GET http://example.com/ HTTP/1.1\r\nHost: example.com\r\nX-Big: ")
		chunk := strings.Repeat("a", 32<<10)
		for n < 64<<20 { // try to send 64 MiB of one header line
			if _, err := w.WriteString(chunk); err != nil {
				break
			}
			n += int64(len(chunk))
		}
		w.Flush()
		sent <- n
	}()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatalf("no answer to an oversized header: %v", err)
	}
	if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("status %d, want 431", resp.StatusCode)
	}
	c.Close()
	if n := <-sent; n >= 64<<20 {
		t.Fatalf("proxy read the whole %d byte header instead of stopping", n)
	}
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	if grew := int64(after.HeapInuse) - int64(before.HeapInuse); grew > 16<<20 {
		t.Fatalf("heap grew by %d MiB", grew>>20)
	}
}

// Fix #1: the limit also applies to later requests on a keep-alive
// connection, and normal requests still work.
func TestHTTPHeaderLimitKeepAlive(t *testing.T) {
	be := backend(t)
	addr := listen(t, &HTTP{Pick: picker(), Log: testLog})
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	br := bufio.NewReader(c)
	host := strings.TrimPrefix(be.URL, "http://")
	io.WriteString(c, "GET "+be.URL+"/one HTTP/1.1\r\nHost: "+host+"\r\nX-Ok: "+strings.Repeat("b", 32<<10)+"\r\n\r\n")
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("normal request: %v %v", resp, err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	go io.WriteString(c, "GET "+be.URL+"/two HTTP/1.1\r\nHost: "+host+"\r\nX-Big: "+strings.Repeat("b", MaxHeaderBytes+1024)+"\r\n\r\n")
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	resp, err = http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("second request: %v %v", resp, err)
	}
}

// Fix #6: a panic while serving one client drops that client only.
func TestPanicDropsOnlyOneClient(t *testing.T) {
	be := tcpServer(t, func(c net.Conn) { io.WriteString(c, "hi"); c.Close() })
	var calls atomic.Int32
	pick := func(net.Addr) (Dialer, func(), error) {
		if calls.Add(1) == 1 {
			panic("boom")
		}
		return direct{}, func() {}, nil
	}
	for name, srv := range map[string]interface{ Serve(net.Listener) error }{
		"socks5": &SOCKS5{Pick: pick, Log: testLog},
		"http":   &HTTP{Pick: pick, Log: testLog},
	} {
		calls.Store(0)
		addr := listen(t, srv)
		var dial func() (net.Conn, error)
		if name == "socks5" {
			d, _ := xproxy.SOCKS5("tcp", addr, nil, xproxy.Direct)
			dial = func() (net.Conn, error) { return d.Dial("tcp", be) }
		} else {
			dial = func() (net.Conn, error) {
				c, err := net.Dial("tcp", addr)
				if err != nil {
					return nil, err
				}
				io.WriteString(c, "CONNECT "+be+" HTTP/1.1\r\nHost: "+be+"\r\n\r\n")
				br := bufio.NewReader(c)
				resp, err := http.ReadResponse(br, nil)
				if err != nil {
					c.Close()
					return nil, err
				}
				if resp.StatusCode != 200 {
					c.Close()
					return nil, errors.New(resp.Status)
				}
				return &bufferedConn{Conn: c, r: br}, nil
			}
		}
		if c, err := dial(); err == nil {
			c.Close()
			t.Fatalf("%s: first client should have been dropped", name)
		}
		c, err := dial()
		if err != nil {
			t.Fatalf("%s: server died after a panic: %v", name, err)
		}
		b, _ := io.ReadAll(c)
		c.Close()
		if string(b) != "hi" {
			t.Fatalf("%s: got %q", name, b)
		}
	}
}

// Fix #7: one public address cannot take more than max_conns_per_ip.
func TestMaxConnsPerIP(t *testing.T) {
	hold := tcpServer(t, func(c net.Conn) { io.Copy(io.Discard, c); c.Close() })
	g := publicGuard(Settings{MaxConnsPerIP: 2})
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: g})
	a := socksDial(t, addr, hold)
	b := socksDial(t, addr, hold)
	third, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	if el := closedWithin(third, 2*time.Second); el < 0 {
		t.Fatal("third connection from the same address was not refused")
	}
	if g.Rejected() != 1 || g.Active() != 2 {
		t.Fatalf("active=%d rejected=%d", g.Active(), g.Rejected())
	}
	a.Close()
	time.Sleep(100 * time.Millisecond)
	socksDial(t, addr, hold).Close()
	b.Close()

	// Trusted (local/private) clients are not limited per address.
	g2 := NewGuard(Settings{MaxConnsPerIP: 1})
	addr2 := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: g2})
	x := socksDial(t, addr2, hold)
	y := socksDial(t, addr2, hold)
	x.Close()
	y.Close()
}

func socksLogin(addr, user, pass, target string) error {
	d, _ := xproxy.SOCKS5("tcp", addr, &xproxy.Auth{User: user, Password: pass}, xproxy.Direct)
	c, err := d.Dial("tcp", target)
	if err == nil {
		c.Close()
	}
	return err
}

// Fix #7: wrong SOCKS5 logins in a row ban the address for a while, even
// for the right password; the ban expires.
func TestSOCKSAuthBan(t *testing.T) {
	be := tcpServer(t, func(c net.Conn) { c.Close() })
	g := publicGuard(Settings{Auth: Auth{Username: "u", Password: "p"}, AuthFailures: 3, BanTime: 700 * time.Millisecond})
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: g})
	if err := socksLogin(addr, "u", "p", be); err != nil {
		t.Fatalf("good login: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := socksLogin(addr, "u", "wrong", be); err == nil {
			t.Fatal("wrong password accepted")
		}
	}
	if err := socksLogin(addr, "u", "p", be); err == nil {
		t.Fatal("banned address was let in")
	}
	if g.Banned() == 0 {
		t.Fatal("ban not counted")
	}
	time.Sleep(800 * time.Millisecond)
	if err := socksLogin(addr, "u", "p", be); err != nil {
		t.Fatalf("ban did not expire: %v", err)
	}
}

// Fix #7: a good login resets the count; local clients are never banned.
func TestAuthBanResetAndTrusted(t *testing.T) {
	be := tcpServer(t, func(c net.Conn) { c.Close() })
	g := publicGuard(Settings{Auth: Auth{Username: "u", Password: "p"}, AuthFailures: 3, BanTime: time.Minute})
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: g})
	for round := 0; round < 3; round++ {
		socksLogin(addr, "u", "x", be)
		socksLogin(addr, "u", "x", be)
		if err := socksLogin(addr, "u", "p", be); err != nil {
			t.Fatalf("round %d: banned before reaching the limit: %v", round, err)
		}
	}
	local := NewGuard(Settings{Auth: Auth{Username: "u", Password: "p"}, AuthFailures: 1, BanTime: time.Minute})
	addr2 := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: local})
	for i := 0; i < 5; i++ {
		socksLogin(addr2, "u", "x", be)
	}
	if err := socksLogin(addr2, "u", "p", be); err != nil {
		t.Fatalf("loopback client got banned: %v", err)
	}
}

func httpProxyStatus(t *testing.T, addr, target, user, pass string) int {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	req := "CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n"
	if user != "" {
		req += "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass)) + "\r\n"
	}
	io.WriteString(c, req+"\r\n")
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return 0 // closed without an answer (banned)
	}
	return resp.StatusCode
}

// Fix #7: for HTTP only wrong credentials count, not the usual first
// request without them.
func TestHTTPAuthBan(t *testing.T) {
	be := tcpServer(t, func(c net.Conn) { c.Close() })
	g := publicGuard(Settings{Auth: Auth{Username: "u", Password: "p"}, AuthFailures: 2, BanTime: time.Minute})
	addr := listen(t, &HTTP{Pick: picker(), Log: testLog, Guard: g})
	for i := 0; i < 5; i++ {
		if code := httpProxyStatus(t, addr, be, "", ""); code != http.StatusProxyAuthRequired {
			t.Fatalf("no credentials: %d", code)
		}
	}
	if code := httpProxyStatus(t, addr, be, "u", "p"); code != 200 {
		t.Fatalf("good login: %d", code)
	}
	httpProxyStatus(t, addr, be, "u", "bad")
	httpProxyStatus(t, addr, be, "u", "bad")
	if code := httpProxyStatus(t, addr, be, "u", "p"); code != 0 {
		t.Fatalf("banned client got HTTP %d", code)
	}
}

// Reload: new settings apply to new connections right away.
func TestGuardUpdate(t *testing.T) {
	be := tcpServer(t, func(c net.Conn) { c.Close() })
	g := NewGuard(Settings{Auth: Auth{Username: "u", Password: "old"}})
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: g})
	if err := socksLogin(addr, "u", "old", be); err != nil {
		t.Fatal(err)
	}
	g.Update(Settings{Auth: Auth{Username: "u", Password: "new"}})
	if err := socksLogin(addr, "u", "old", be); err == nil {
		t.Fatal("old password still accepted after update")
	}
	if err := socksLogin(addr, "u", "new", be); err != nil {
		t.Fatalf("new password rejected: %v", err)
	}
}

func TestClientKeyAndTrusted(t *testing.T) {
	a := clientKey(&net.TCPAddr{IP: net.ParseIP("2001:db8:1:2:aaaa::1"), Port: 1})
	b := clientKey(&net.TCPAddr{IP: net.ParseIP("2001:db8:1:2:bbbb::9"), Port: 2})
	if a != b || a.String() != "2001:db8:1:2::" {
		t.Fatalf("IPv6 clients of one /64 should share a key: %v %v", a, b)
	}
	if k := clientKey(&net.TCPAddr{IP: net.ParseIP("::ffff:1.2.3.4")}); k.String() != "1.2.3.4" {
		t.Fatalf("mapped IPv4: %v", k)
	}
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.1.2.3": true, "192.168.1.5": true, "172.17.0.1": true,
		"100.100.1.1": true, "fd00::1": true, "fe80::1": true, "8.8.8.8": false, "2a01:4f8::1": false,
	} {
		if got := trustedAddr(netip.MustParseAddr(ip)); got != want {
			t.Errorf("trusted(%s) = %v", ip, got)
		}
	}
}

func TestFailMapBounded(t *testing.T) {
	g := publicGuard(Settings{AuthFailures: 100, BanTime: time.Minute})
	for i := 0; i < maxFailEntries*2; i++ {
		ip := netip.AddrFrom4([4]byte{11, byte(i >> 16), byte(i >> 8), byte(i)})
		g.LoginFailed(&net.TCPAddr{IP: ip.AsSlice()})
	}
	if n := len(g.fails); n > maxFailEntries {
		t.Fatalf("fail map grew to %d entries", n)
	}
}
