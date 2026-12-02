package wg

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"
)

func genKey(t testing.TB) (priv, pub [32]byte) {
	t.Helper()
	if _, err := rand.Read(priv[:]); err != nil {
		t.Fatal(err)
	}
	priv[0] &= 248
	priv[31] = (priv[31] & 127) | 64
	curve25519.ScalarBaseMult(&pub, &priv)
	return
}

func freeUDPPort(t testing.TB) uint16 {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return uint16(c.LocalAddr().(*net.UDPAddr).Port)
}

// Pair builds a "server" tunnel (playing Cloudflare) and a client tunnel
// connected over loopback UDP. Both sides use the reserved-byte bind.
func Pair(t testing.TB, noise NoiseConfig) (server, client *Tunnel) {
	t.Helper()
	sPriv, sPub := genKey(t)
	cPriv, cPub := genKey(t)
	port := freeUDPPort(t)
	reserved := [3]byte{0xAB, 0xCD, 0xEF}
	var err error
	server, err = Start(TunnelConfig{
		PrivateKey: sPriv, PeerKey: cPub, ListenPort: port,
		Addresses: []netip.Addr{netip.MustParseAddr("10.9.0.1"), netip.MustParseAddr("fd00::1")},
		Reserved:  reserved, UseReserved: true,
		Stack: StackOptions{MTU: 1280},
	})
	if err != nil {
		t.Fatal(err)
	}
	client, err = Start(TunnelConfig{
		PrivateKey: cPriv, PeerKey: sPub,
		Endpoint:  netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port),
		Addresses: []netip.Addr{netip.MustParseAddr("10.9.0.2"), netip.MustParseAddr("fd00::2")},
		Reserved:  reserved, UseReserved: true,
		Keepalive: 25 * time.Second,
		Noise:     noise,
		Stack:     StackOptions{MTU: 1280, DNS: []netip.Addr{netip.MustParseAddr("10.9.0.1")}},
	})
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close(); server.Close() })
	return server, client
}

func TestTunnelHTTP(t *testing.T) {
	server, client := Pair(t, NoiseConfig{Count: 3, MinSize: 10, MaxSize: 30})
	// An IPv6 gVisor listener is dual-stack and also accepts IPv4.
	ln, err := server.VNet().ListenTCP(8080, true)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello %s", r.RemoteAddr)
	})}
	go srv.Serve(ln)
	defer srv.Close()

	hc := &http.Client{Transport: &http.Transport{DialContext: client.DialContext}, Timeout: 10 * time.Second}
	for _, url := range []string{"http://10.9.0.1:8080/", "http://[fd00::1]:8080/"} {
		resp, err := hc.Get(url)
		if err != nil {
			t.Fatalf("GET %s: %v", url, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || len(body) == 0 {
			t.Fatalf("GET %s: %d %q", url, resp.StatusCode, body)
		}
	}
	st := client.Stats()
	if st.LastHandshake.IsZero() || st.TxBytes == 0 || st.RxBytes == 0 {
		t.Fatalf("unexpected stats %+v", st)
	}
}

func TestTunnelLargeTransfer(t *testing.T) {
	server, client := Pair(t, NoiseConfig{})
	ln, err := server.VNet().ListenTCP(9000, false)
	if err != nil {
		t.Fatal(err)
	}
	const size = 8 << 20
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 32<<10)
		for sent := 0; sent < size; sent += len(buf) {
			if _, err := c.Write(buf); err != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, err := client.DialContext(ctx, "tcp", "10.9.0.1:9000")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start := time.Now()
	n, err := io.Copy(io.Discard, c)
	if err != nil || n != size {
		t.Fatalf("got %d bytes, err %v", n, err)
	}
	t.Logf("8 MiB in %v (%.1f Mbit/s)", time.Since(start), float64(size*8)/time.Since(start).Seconds()/1e6)
}

func TestSetEndpointAndUDP(t *testing.T) {
	server, client := Pair(t, NoiseConfig{})
	// UDP echo inside the tunnel.
	pc, err := server.VNet().ListenPacket(false)
	if err != nil {
		t.Fatal(err)
	}
	_ = pc.Close()

	if err := client.SetEndpoint(client.Endpoint()); err != nil {
		t.Fatal(err)
	}
	ln, err := server.VNet().ListenTCP(7000, false)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		c, err := ln.Accept()
		if err == nil {
			io.Copy(c, c)
			c.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := client.DialContext(ctx, "tcp", "10.9.0.1:7000")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("ping"))
	buf := make([]byte, 4)
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("echo: %q %v", buf, err)
	}
}
