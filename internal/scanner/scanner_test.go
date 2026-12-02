package scanner

import (
	"context"
	"crypto/rand"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"

	"github.com/iprodev/LightWarp/internal/wg"
)

func key(t *testing.T) (priv, pub [32]byte) {
	t.Helper()
	rand.Read(priv[:])
	priv[0] &= 248
	priv[31] = (priv[31] & 127) | 64
	curve25519.ScalarBaseMult(&pub, &priv)
	return
}

// A real wireguard-go responder must accept our hand-built initiation.
func TestProbeAgainstWireGuardGo(t *testing.T) {
	sPriv, sPub := key(t)
	cPriv, cPub := key(t)
	c, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	port := uint16(c.LocalAddr().(*net.UDPAddr).Port)
	c.Close()

	res := [3]byte{7, 8, 9}
	srv, err := wg.Start(wg.TunnelConfig{
		PrivateKey: sPriv, PeerKey: cPub, ListenPort: port,
		Addresses: []netip.Addr{netip.MustParseAddr("10.1.0.1")},
		Reserved:  res, UseReserved: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ep := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
	id := Identity{PrivateKey: cPriv, PeerKey: sPub, Reserved: res, UseReserved: true}
	rtt, err := Probe(context.Background(), id, ep, 2*time.Second, wg.NoiseConfig{Count: 2, MinSize: 5, MaxSize: 9})
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	t.Logf("handshake rtt %v", rtt)

	// Wrong peer key: the responder must stay silent.
	_, other := key(t)
	bad := Identity{PrivateKey: cPriv, PeerKey: other}
	if _, err := Probe(context.Background(), bad, ep, 300*time.Millisecond, wg.NoiseConfig{}); err == nil {
		t.Fatal("expected timeout for a wrong peer key")
	}

	// Scan with one good and one dead endpoint.
	time.Sleep(50 * time.Millisecond) // respect wireguard-go's initiation flood limit
	dead := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), 9)
	results, err := Scan(context.Background(), Options{
		Identities: []Identity{id}, Candidates: []netip.AddrPort{ep, dead},
		Rate: 20, Timeout: 500 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Endpoint != ep {
		t.Fatalf("results %+v", results)
	}
}

func TestCandidates(t *testing.T) {
	c := Candidates(200, true, true, nil)
	if len(c) != 200 {
		t.Fatalf("got %d", len(c))
	}
	var p4, p6 []netip.Prefix
	for _, s := range Prefixes4 {
		p4 = append(p4, netip.MustParsePrefix(s))
	}
	for _, s := range Prefixes6 {
		p6 = append(p6, netip.MustParsePrefix(s))
	}
	for _, ap := range c {
		in := false
		for _, p := range append(p4, p6...) {
			if p.Contains(ap.Addr()) {
				in = true
			}
		}
		if !in {
			t.Fatalf("%v outside WARP ranges", ap)
		}
	}
}
