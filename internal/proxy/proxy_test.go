package proxy

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// direct is a Dialer that uses the host network (stands in for a tunnel).
type direct struct{}

func (direct) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, address)
}

func (direct) LookupHost(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func (direct) ListenPacket(v6 bool) (net.PacketConn, error) {
	if v6 {
		return net.ListenPacket("udp6", "[::1]:0")
	}
	return net.ListenPacket("udp4", "127.0.0.1:0")
}

func picker() Picker {
	return func(net.Addr) (Dialer, func(), error) { return direct{}, func() {}, nil }
}

var testLog = slog.New(slog.NewTextHandler(io.Discard, nil))

func listen(t *testing.T, srv interface{ Serve(net.Listener) error }) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().String()
}

func backend(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "ok %s %s", r.Method, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSOCKS5Connect(t *testing.T) {
	be := backend(t)
	addr := listen(t, &SOCKS5{Pick: picker(), Guard: NewGuard(Settings{Auth: Auth{Username: "u", Password: "p"}}), Log: testLog})

	// Wrong password must fail.
	bad, _ := xproxy.SOCKS5("tcp", addr, &xproxy.Auth{User: "u", Password: "x"}, xproxy.Direct)
	if c, err := bad.Dial("tcp", strings.TrimPrefix(be.URL, "http://")); err == nil {
		c.Close()
		t.Fatal("expected auth failure")
	}

	d, err := xproxy.SOCKS5("tcp", addr, &xproxy.Auth{User: "u", Password: "p"}, xproxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	hc := &http.Client{Transport: &http.Transport{DialContext: d.(xproxy.ContextDialer).DialContext}, Timeout: 5 * time.Second}
	for i := 0; i < 3; i++ {
		resp, err := hc.Get(be.URL + "/x")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != "ok GET /x" {
			t.Fatalf("body %q", b)
		}
	}
}

func TestSOCKS5DomainAndRefused(t *testing.T) {
	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog})
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // nothing listens there now

	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte{5, 1, 0})
	buf := make([]byte, 2)
	io.ReadFull(c, buf)
	host := "localhost"
	req := []byte{5, 1, 0, atypDomain, byte(len(host))}
	req = append(req, host...)
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	c.Write(req)
	rep := make([]byte, 10)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatal(err)
	}
	if rep[1] != repConnRefused && rep[1] != repHostUnreachable && rep[1] != repGeneralFailure {
		t.Fatalf("unexpected reply code %d", rep[1])
	}
}

func TestSOCKS5UDPAssociate(t *testing.T) {
	// UDP echo server.
	echo, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		b := make([]byte, 2048)
		for {
			n, a, err := echo.ReadFromUDP(b)
			if err != nil {
				return
			}
			echo.WriteToUDP(b[:n], a)
		}
	}()

	addr := listen(t, &SOCKS5{Pick: picker(), Log: testLog})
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
		t.Fatalf("associate reply %v %v", rep, err)
	}
	relayAddr := &net.UDPAddr{IP: net.IP(rep[4:8]), Port: int(binary.BigEndian.Uint16(rep[8:10]))}

	uc, err := net.DialUDP("udp4", nil, relayAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer uc.Close()
	ep := echo.LocalAddr().(*net.UDPAddr).AddrPort()
	pkt := appendAddr([]byte{0, 0, 0}, ep)
	pkt = append(pkt, "hello-udp"...)
	uc.Write(pkt)
	uc.SetReadDeadline(time.Now().Add(3 * time.Second))
	b := make([]byte, 2048)
	n, err := uc.Read(b)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(b[:n]), "hello-udp") || b[3] != atypIPv4 {
		t.Fatalf("got %q", b[:n])
	}
}

func TestHTTPProxy(t *testing.T) {
	be := backend(t)
	addr := listen(t, &HTTP{Pick: picker(), Guard: NewGuard(Settings{Auth: Auth{Username: "u", Password: "p"}}), Log: testLog})

	// Plain HTTP with keep-alive, two requests on one connection.
	pu, _ := url.Parse("http://u:p@" + addr)
	hc := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}, Timeout: 5 * time.Second}
	for _, p := range []string{"/a", "/b"} {
		resp, err := hc.Get(be.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != "ok GET "+p {
			t.Fatalf("body %q", b)
		}
	}

	// Missing credentials -> 407.
	noAuth, _ := url.Parse("http://" + addr)
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(noAuth)}}).Get(be.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusProxyAuthRequired {
		t.Fatalf("status %d", resp.StatusCode)
	}

	// CONNECT tunnelling.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	host := strings.TrimPrefix(be.URL, "http://")
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic dTpw\r\n\r\nGET /tunnel HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host, host, host)
	br := bufio.NewReader(c)
	line, _ := br.ReadString('\n')
	if !strings.Contains(line, "200") {
		t.Fatalf("connect: %q", line)
	}
	br.ReadString('\n') // blank line
	resp, err = http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	if string(b) != "ok GET /tunnel" {
		t.Fatalf("tunnel body %q", b)
	}
}
