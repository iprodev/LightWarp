package proxy

import (
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// tcpServer accepts connections and hands them to fn.
func tcpServer(t *testing.T, fn func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go fn(c)
		}
	}()
	return ln.Addr().String()
}

func socksDial(t *testing.T, proxyAddr, target string) net.Conn {
	t.Helper()
	d, _ := xproxy.SOCKS5("tcp", proxyAddr, nil, xproxy.Direct)
	c, err := d.Dial("tcp", target)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// closedWithin reports how long until c is closed by the other side.
func closedWithin(c net.Conn, max time.Duration) time.Duration {
	start := time.Now()
	c.SetReadDeadline(start.Add(max))
	buf := make([]byte, 64)
	for {
		if _, err := c.Read(buf); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return -1
			}
			return time.Since(start)
		}
	}
}

// Fix #8: idle and half-closed connections are reaped.
func TestRelayIdleTimeout(t *testing.T) {
	const idle = 300 * time.Millisecond
	silent := tcpServer(t, func(c net.Conn) { time.Sleep(5 * time.Second); c.Close() })
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: NewGuard(Settings{IdleTimeout: idle})})

	c := socksDial(t, addr, silent)
	if el := closedWithin(c, 3*time.Second); el < 0 || el < idle/2 {
		t.Fatalf("idle connection not reaped (got %v)", el)
	}
	c.Close()

	// Half-closed: client finished sending, server never answers or closes.
	c = socksDial(t, addr, silent)
	c.Write([]byte("bye"))
	c.(interface{ CloseWrite() error }).CloseWrite()
	if el := closedWithin(c, 3*time.Second); el < 0 {
		t.Fatal("half-closed connection not reaped")
	}
	c.Close()
}

// A slow but steady stream must survive although one direction is idle.
func TestRelayIdleKeepsActiveStream(t *testing.T) {
	const idle = 300 * time.Millisecond
	ticker := tcpServer(t, func(c net.Conn) {
		defer c.Close()
		for i := 0; i < 12; i++ {
			c.Write([]byte{'x'})
			time.Sleep(100 * time.Millisecond)
		}
	})
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: NewGuard(Settings{IdleTimeout: idle})})
	c := socksDial(t, addr, ticker)
	defer c.Close()
	b, err := io.ReadAll(c)
	if err != nil || len(b) != 12 {
		t.Fatalf("stream cut after %d bytes: %v", len(b), err)
	}
}

// Fix #8: the connection cap refuses extra clients immediately.
func TestConnLimit(t *testing.T) {
	hold := tcpServer(t, func(c net.Conn) { io.Copy(io.Discard, c); c.Close() })
	lim := NewGuard(Settings{MaxConns: 2})
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: lim})
	a := socksDial(t, addr, hold)
	b := socksDial(t, addr, hold)
	third, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	if el := closedWithin(third, 2*time.Second); el < 0 {
		t.Fatal("third connection was not refused")
	}
	if lim.Rejected() != 1 || lim.Active() != 2 {
		t.Fatalf("active=%d rejected=%d", lim.Active(), lim.Rejected())
	}
	a.Close()
	time.Sleep(100 * time.Millisecond)
	c := socksDial(t, addr, hold) // a slot is free again
	c.Close()
	b.Close()
}

// Fix #8: a quiet UDP association is closed after the idle timeout.
func TestUDPAssociateIdle(t *testing.T) {
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog, Guard: NewGuard(Settings{IdleTimeout: 300 * time.Millisecond})})
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte{5, 1, 0})
	io.ReadFull(c, make([]byte, 2))
	c.Write([]byte{5, cmdAssociate, 0, atypIPv4, 0, 0, 0, 0, 0, 0})
	rep := make([]byte, 10)
	if _, err := io.ReadFull(c, rep); err != nil || rep[1] != 0 {
		t.Fatalf("associate: %v %v", rep, err)
	}
	_ = binary.BigEndian.Uint16(rep[8:10])
	if el := closedWithin(c, 3*time.Second); el < 0 {
		t.Fatal("idle UDP association kept open")
	}
}

// Fix #8: an upstream that never answers a plain HTTP request is dropped.
func TestHTTPStuckUpstream(t *testing.T) {
	stuck := tcpServer(t, func(c net.Conn) { time.Sleep(5 * time.Second); c.Close() })
	addr := listen(t, &HTTP{Pick: picker(), Log: testLog, Guard: NewGuard(Settings{IdleTimeout: 300 * time.Millisecond})})
	pu, _ := url.Parse("http://" + addr)
	hc := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}, Timeout: 4 * time.Second}
	start := time.Now()
	resp, err := hc.Get("http://" + stuck + "/")
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("status %d", resp.StatusCode)
		}
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("stuck upstream held the client for %v", time.Since(start))
	}
}
