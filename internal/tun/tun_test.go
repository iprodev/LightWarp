package tun

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/proxy"
	"github.com/iprodev/LightWarp/internal/wg"
)

// pipeDev is the TUN side of an in-memory link to a "phone" network stack.
type pipeDev struct {
	in     chan []byte
	phone  *wg.VNet
	closed chan struct{}
	once   sync.Once
}

func (d *pipeDev) Read(p []byte) (int, error) {
	select {
	case b := <-d.in:
		return copy(p, b), nil
	case <-d.closed:
		return 0, os.ErrClosed
	}
}

func (d *pipeDev) Write(p []byte) (int, error) {
	select {
	case <-d.closed:
		return 0, os.ErrClosed
	default:
	}
	b := append([]byte(nil), p...)
	if _, err := d.phone.Write([][]byte{b}, 0); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (d *pipeDev) Close() error {
	d.once.Do(func() { close(d.closed) })
	return nil
}

// phone returns a userspace stack whose packets all go to a new Stack, like
// the apps of a phone whose VPN is LightWarp.
func phone(t *testing.T, pick proxy.Picker) (*wg.VNet, *Stack) {
	t.Helper()
	p, err := wg.NewVNet([]netip.Addr{netip.MustParseAddr("172.19.0.1"), netip.MustParseAddr("fd66::1")}, wg.StackOptions{MTU: 1500})
	if err != nil {
		t.Fatal(err)
	}
	dev := &pipeDev{in: make(chan []byte, 256), phone: p, closed: make(chan struct{})}
	go func() {
		bufs := [][]byte{make([]byte, 2048)}
		sizes := []int{0}
		for {
			n, err := p.Read(bufs, sizes, 0)
			if err != nil {
				return
			}
			if n == 1 {
				select {
				case dev.in <- append([]byte(nil), bufs[0][:sizes[0]]...):
				case <-dev.closed:
					return
				}
			}
		}
	}()
	s, err := Start(dev, Options{MTU: 1500, Pick: pick})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.Close()
		_ = p.Close()
	})
	return p, s
}

// internet sends every TCP and UDP target to local echo servers.
type internet struct {
	tcp     string
	udp     *net.UDPAddr
	mu      sync.Mutex
	targets []string
	fail    error
}

func newInternet(t *testing.T) *internet {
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
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo(bytes.ToUpper(buf[:n]), from)
		}
	}()
	return &internet{tcp: ln.Addr().String(), udp: pc.LocalAddr().(*net.UDPAddr)}
}

func (n *internet) pick(net.Addr) (proxy.Dialer, func(), error) { return n, func() {}, nil }

func (n *internet) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	n.mu.Lock()
	n.targets = append(n.targets, network+" "+address)
	fail := n.fail
	n.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	var d net.Dialer
	return d.DialContext(ctx, network, n.tcp)
}

func (n *internet) LookupHost(context.Context, string) ([]netip.Addr, error) {
	return nil, errors.New("no")
}

func (n *internet) ListenPacket(bool) (net.PacketConn, error) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return &rewrite{PacketConn: pc, n: n}, nil
}

// rewrite sends every datagram to the echo server and makes the answers
// look like they came from the original target.
type rewrite struct {
	net.PacketConn
	n  *internet
	to net.Addr
}

func (r *rewrite) WriteTo(p []byte, to net.Addr) (int, error) {
	r.n.mu.Lock()
	r.n.targets = append(r.n.targets, "udp "+to.String())
	r.n.mu.Unlock()
	r.to = to
	return r.PacketConn.WriteTo(p, r.n.udp)
}

func (r *rewrite) ReadFrom(p []byte) (int, net.Addr, error) {
	n, _, err := r.PacketConn.ReadFrom(p)
	return n, r.to, err
}

func (n *internet) seen() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.targets...)
}

func TestTCPThroughTunnel(t *testing.T) {
	inet := newInternet(t)
	p, s := phone(t, inet.pick)
	for _, target := range []string{"203.0.113.7:443", "[2001:db8::7]:80"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		c, err := p.DialAddr(ctx, "tcp", netip.MustParseAddrPort(target))
		cancel()
		if err != nil {
			t.Fatalf("dial %s: %v", target, err)
		}
		msg := bytes.Repeat([]byte("lightwarp "), 50000) // 500 KB, many segments
		go func() { _, _ = c.Write(msg) }()
		got := make([]byte, len(msg))
		_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.ReadFull(c, got); err != nil {
			t.Fatalf("%s: read: %v", target, err)
		}
		if !bytes.Equal(got, msg) {
			t.Fatalf("%s: echo differs", target)
		}
		c.Close()
	}
	seen := inet.seen()
	if len(seen) != 2 || seen[0] != "tcp 203.0.113.7:443" || seen[1] != "tcp [2001:db8::7]:80" {
		t.Fatalf("tunnel dials = %v", seen)
	}
	st := s.Stats()
	if st.RxBytes < 1_000_000 || st.TxBytes < 1_000_000 {
		t.Fatalf("stats = %+v", st)
	}
}

func TestRefusedWhenTunnelFails(t *testing.T) {
	inet := newInternet(t)
	inet.fail = errors.New("connection refused")
	p, _ := phone(t, inet.pick)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	_, err := p.DialAddr(ctx, "tcp", netip.MustParseAddrPort("198.51.100.1:22"))
	if err == nil {
		t.Fatal("dial succeeded")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("refusal took %v; the app should see a reset, not a timeout (%v)", time.Since(start), err)
	}
}

func TestNoTunnelRefuses(t *testing.T) {
	p, _ := phone(t, func(net.Addr) (proxy.Dialer, func(), error) { return nil, nil, proxy.ErrNoEgress })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := p.DialAddr(ctx, "tcp", netip.MustParseAddrPort("198.51.100.1:80")); err == nil {
		t.Fatal("dial succeeded without a tunnel")
	}
}

func TestUDPThroughTunnel(t *testing.T) {
	inet := newInternet(t)
	p, _ := phone(t, inet.pick)
	for _, target := range []string{"1.1.1.1:53", "[2606:4700:4700::1111]:53", "203.0.113.9:443"} {
		c, err := p.DialAddr(context.Background(), "udp", netip.MustParseAddrPort(target))
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			if _, err := c.Write([]byte("query")); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 100)
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			n, err := c.Read(buf)
			if err != nil {
				t.Fatalf("%s: %v", target, err)
			}
			if string(buf[:n]) != "QUERY" {
				t.Fatalf("%s: got %q", target, buf[:n])
			}
		}
		c.Close()
	}
	want := map[string]bool{"udp 1.1.1.1:53": true, "udp [2606:4700:4700::1111]:53": true, "udp 203.0.113.9:443": true}
	for _, s := range inet.seen() {
		if !want[s] {
			t.Fatalf("unexpected target %q in %v", s, inet.seen())
		}
	}
}

func TestCloseStopsFlows(t *testing.T) {
	inet := newInternet(t)
	p, s := phone(t, inet.pick)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := p.DialAddr(ctx, "tcp", netip.MustParseAddrPort("203.0.113.7:443"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	if got := s.Stats().Flows; got != 1 {
		t.Fatalf("flows = %d, want 1", got)
	}
	closed := make(chan struct{})
	go func() { _ = s.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close hangs with an open flow")
	}
	if s.Err() != nil {
		t.Fatalf("Err after Close = %v", s.Err())
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.Stats().Flows != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := s.Stats().Flows; got != 0 {
		t.Fatalf("flows after Close = %d", got)
	}
}

func TestDeviceFailureStops(t *testing.T) {
	inet := newInternet(t)
	p, err := wg.NewVNet([]netip.Addr{netip.MustParseAddr("172.19.0.1")}, wg.StackOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	dev := &pipeDev{in: make(chan []byte), phone: p, closed: make(chan struct{})}
	s, err := Start(dev, Options{Pick: inet.pick})
	if err != nil {
		t.Fatal(err)
	}
	_ = dev.Close() // the app closed the VPN
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("stack did not stop when the device went away")
	}
	if s.Err() == nil {
		t.Fatal("Err is nil after a device failure")
	}
}
