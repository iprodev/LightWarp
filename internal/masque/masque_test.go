package masque

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

func tunnelConfig(t *testing.T, srv *fakewarp.MasqueServer, a *warp.Account) Config {
	t.Helper()
	priv, err := a.MasquePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	peer, err := a.MasquePeerPublicKey()
	if err != nil {
		t.Fatal(err)
	}
	addrs, _ := a.Addresses()
	return Config{
		PrivateKey: priv, PeerKey: peer, Addresses: addrs,
		Endpoint:       netip.MustParseAddrPort(srv.Endpoint()),
		Keepalive:      5 * time.Second,
		Stack:          wg.StackOptions{MTU: 1280},
		ConnectTimeout: 5 * time.Second,
	}
}

func get(t *testing.T, tun *Tunnel, path string) (string, error) {
	t.Helper()
	hc := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: tun.DialContext}}
	resp, err := hc.Get("http://" + fakewarp.ServerIP + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func startEdge(t *testing.T, n int) *fakewarp.MasqueServer {
	t.Helper()
	srv, err := fakewarp.StartMasque(n)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return srv
}

// The client talks CONNECT-IP to an independent HTTP/3 implementation and
// carries TCP both ways, including a 2 MiB download.
func TestTunnelCarriesTraffic(t *testing.T) {
	srv := startEdge(t, 1)
	a := srv.Accounts[0]
	tun, err := Start(tunnelConfig(t, srv, a))
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	body, err := get(t, tun, "/whoami")
	if err != nil || body != a.AddressV4 {
		t.Fatalf("whoami = %q, %v", body, err)
	}
	blob, err := get(t, tun, "/blob")
	if err != nil || len(blob) != 2<<20 {
		t.Fatalf("blob: %d bytes, %v", len(blob), err)
	}
	st := tun.Stats()
	if st.RxBytes < 2<<20 || st.TxBytes == 0 || st.LastHandshake.IsZero() {
		t.Fatalf("stats %+v", st)
	}
}

// A dropped connection is re-established by the tunnel itself.
func TestTunnelReconnects(t *testing.T) {
	srv := startEdge(t, 1)
	tun, err := Start(tunnelConfig(t, srv, srv.Accounts[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	if _, err := get(t, tun, "/whoami"); err != nil {
		t.Fatal(err)
	}
	srv.DropAll()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := get(t, tun, "/whoami"); err == nil && srv.Connects.Load() >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no reconnect (connects=%d)", srv.Connects.Load())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// SetEndpoint moves the tunnel to another edge address.
func TestSetEndpoint(t *testing.T) {
	srv := startEdge(t, 1)
	tun, err := Start(tunnelConfig(t, srv, srv.Accounts[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	other := netip.MustParseAddrPort(strings.Replace(srv.Endpoint(), "127.0.0.1", "127.0.0.2", 1))
	// 127.0.0.2 reaches the same socket only if it listens on all of
	// 127/8; here it does not, so first point at a dead address and then
	// back: the tunnel must follow both moves.
	if err := tun.SetEndpoint(other); err != nil {
		t.Fatal(err)
	}
	if tun.Endpoint() != other {
		t.Fatal("endpoint not updated")
	}
	if err := tun.SetEndpoint(netip.MustParseAddrPort(srv.Endpoint())); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := get(t, tun, "/whoami"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("tunnel did not come back after endpoint changes")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// The endpoint certificate is pinned: a different key is refused.
func TestPinnedEndpointKey(t *testing.T) {
	srv := startEdge(t, 1)
	cfg := tunnelConfig(t, srv, srv.Accounts[0])
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cfg.PeerKey = &other.PublicKey
	if _, err := Start(cfg); err == nil || !strings.Contains(err.Error(), "key from the WARP API") {
		t.Fatalf("expected a pinning error, got %v", err)
	}
}

// A key the edge does not know gets a clear error, not a hang.
func TestUnenrolledKey(t *testing.T) {
	srv := startEdge(t, 1)
	cfg := tunnelConfig(t, srv, srv.Accounts[0])
	cfg.PrivateKey, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	_, err := Start(cfg)
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("expected HTTP 403, got %v", err)
	}
	if srv.Refused.Load() != 1 {
		t.Fatalf("refused = %d", srv.Refused.Load())
	}
}

// No answer at all (UDP blocked) fails within the timeout.
func TestBlockedEndpoint(t *testing.T) {
	srv := startEdge(t, 1)
	cfg := tunnelConfig(t, srv, srv.Accounts[0])
	pc, _ := net.ListenPacket("udp4", "127.0.0.1:0") // swallows everything
	defer pc.Close()
	cfg.Endpoint = netip.MustParseAddrPort(pc.LocalAddr().String())
	cfg.ConnectTimeout = 2 * time.Second
	start := time.Now()
	_, err := Start(cfg)
	if err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Fatalf("expected a timeout error, got %v", err)
	}
	if time.Since(start) > 6*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

func TestRequestEncoding(t *testing.T) {
	b, err := connectRequest(connectAuthority, connectProtocol)
	if err != nil {
		t.Fatal(err)
	}
	if b[0] != frameHeaders {
		t.Fatalf("frame type %d", b[0])
	}
	cs := controlStream()
	if cs[0] != streamTypeControl || cs[1] != frameSettings {
		t.Fatalf("control stream % x", cs)
	}
}

func verifyChecksum(b []byte, sum uint32) bool { return checksum(b, sum) == 0 }

// The "packet too big" answers are well-formed and quote the packet.
func TestPacketTooBig(t *testing.T) {
	v4 := make([]byte, 1280)
	v4[0], v4[9] = 0x45, 6 // TCP
	binary.BigEndian.PutUint16(v4[2:4], 1280)
	binary.BigEndian.PutUint16(v4[6:8], 0x4000) // DF
	copy(v4[12:16], []byte{172, 16, 0, 2})
	copy(v4[16:20], []byte{1, 1, 1, 1})
	icmp := packetTooBig(v4, 1200)
	if icmp == nil || icmp[9] != 1 || icmp[20] != 3 || icmp[21] != 4 {
		t.Fatalf("bad ICMPv4: % x", icmp[:28])
	}
	if mtu := binary.BigEndian.Uint16(icmp[26:28]); mtu != 1200 {
		t.Fatalf("mtu %d", mtu)
	}
	if !verifyChecksum(icmp[:20], 0) || !verifyChecksum(icmp[20:], 0) {
		t.Fatal("bad IPv4/ICMP checksum")
	}
	if string(icmp[12:16]) != string(v4[16:20]) || string(icmp[16:20]) != string(v4[12:16]) {
		t.Fatal("addresses not swapped")
	}
	if len(icmp) > 576 {
		t.Fatalf("ICMPv4 error of %d bytes", len(icmp))
	}

	v6 := make([]byte, 1280)
	v6[0], v6[6] = 0x60, 6
	binary.BigEndian.PutUint16(v6[4:6], 1240)
	v6[23], v6[39] = 2, 1
	icmp6 := packetTooBig(v6, 1300)
	if icmp6 == nil || icmp6[6] != 58 || icmp6[40] != 2 || binary.BigEndian.Uint32(icmp6[44:48]) != 1300 {
		t.Fatalf("bad ICMPv6")
	}
	var sum uint32
	for i := 8; i < 40; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(icmp6[i : i+2]))
	}
	sum += uint32(len(icmp6)-40) + 58
	if !verifyChecksum(icmp6[40:], sum) || len(icmp6) > 1280 {
		t.Fatalf("bad ICMPv6 checksum or size %d", len(icmp6))
	}

	// Never answer an ICMP error with another one.
	errPkt := append([]byte(nil), v4[:28]...)
	errPkt[9], errPkt[20] = 1, 3
	if packetTooBig(errPkt, 1200) != nil {
		t.Fatal("answered an ICMP error")
	}
	if packetTooBig([]byte{0x45}, 1200) != nil {
		t.Fatal("answered a truncated packet")
	}
}

// Uploads start before QUIC has grown its packet size: full-size TCP
// segments do not fit into a datagram yet. The "packet too big" answer must
// make TCP use smaller segments at once instead of stalling.
func TestUploadAdaptsToDatagramSize(t *testing.T) {
	srv := startEdge(t, 1)
	tun, err := Start(tunnelConfig(t, srv, srv.Accounts[0]))
	if err != nil {
		t.Fatal(err)
	}
	defer tun.Close()
	hc := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DialContext: tun.DialContext}}
	start := time.Now()
	resp, err := hc.Post("http://"+fakewarp.ServerIP+"/sink", "application/octet-stream", strings.NewReader(strings.Repeat("x", 1<<20)))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "1048576" {
		t.Fatalf("server got %s bytes", b)
	}
	t.Logf("1 MiB upload took %v, %d packet-too-big answers", time.Since(start), tun.tooBig.Load())
	if time.Since(start) > 10*time.Second {
		t.Fatal("upload stalled")
	}
}

// Probe needs no enrolled key: the edge answering is enough.
func TestProbe(t *testing.T) {
	srv := startEdge(t, 0)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rtt, err := Probe(ctx, netip.MustParseAddrPort(srv.Endpoint()), "")
	if err != nil || rtt <= 0 {
		t.Fatalf("probe: %v %v", rtt, err)
	}
	pc, _ := net.ListenPacket("udp4", "127.0.0.1:0")
	defer pc.Close()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	if _, err := Probe(ctx2, netip.MustParseAddrPort(pc.LocalAddr().String()), ""); err == nil {
		t.Fatal("a silent port answered")
	}
}
