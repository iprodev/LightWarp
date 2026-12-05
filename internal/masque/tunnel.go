// Package masque runs a Cloudflare WARP tunnel over MASQUE: IP packets in
// HTTP/3 datagrams (CONNECT-IP, RFC 9484) on a QUIC connection to UDP 443.
// To a network it looks like ordinary HTTP/3 traffic, which helps where
// WireGuard is blocked. Packets go to and from the same userspace TCP/IP
// stack the WireGuard tunnels use.
package masque

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/quicvarint"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/internal/safe"
	"github.com/iprodev/LightWarp/internal/wg"
)

const (
	// DefaultSNI is the server name the official client sends.
	DefaultSNI = "consumer-masque.cloudflareclient.com"
	// authority and protocol of the CONNECT-IP request Cloudflare expects.
	connectAuthority = "cloudflareaccess.com"
	connectProtocol  = "cf-connect-ip"

	defaultConnectTimeout = 15 * time.Second
	maxBackoff            = 30 * time.Second
	// headroom in front of each outgoing packet for the quarter stream ID
	// and context ID varints.
	headroom = 16
)

// Ports the MASQUE edge listens on (UDP), default first.
var Ports = []uint16{443, 500, 1701, 4500, 4443, 8443, 8095}

// Config describes one MASQUE tunnel.
type Config struct {
	PrivateKey *ecdsa.PrivateKey // our enrolled key (TLS client certificate)
	PeerKey    *ecdsa.PublicKey  // the endpoint's key; its certificate is pinned to it
	Addresses  []netip.Addr      // tunnel addresses
	Endpoint   netip.AddrPort
	SNI        string
	Keepalive  time.Duration
	Stack      wg.StackOptions
	Logger     *slog.Logger
	// ConnectTimeout bounds one connection attempt (QUIC handshake and
	// CONNECT-IP request). Default 15s.
	ConnectTimeout time.Duration
}

// Tunnel is a running MASQUE tunnel. It reconnects on its own when the QUIC
// connection breaks; the TCP/IP stack and the proxied connections survive
// short interruptions.
type Tunnel struct {
	cfg  Config
	log  *slog.Logger
	vnet *wg.VNet

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	kick   chan struct{}
	// icmp hands "packet too big" answers to a goroutine that feeds them
	// into the stack. The outbound goroutine must not do it itself: the
	// stack reacts by sending right away, and only outbound reads those
	// packets.
	icmp chan []byte

	mu   sync.Mutex
	ep   netip.AddrPort
	sess *session // nil while (re)connecting

	rx, tx      atomic.Uint64
	tooBig      atomic.Uint64 // "packet too big" answers given to the stack
	connectedAt atomic.Int64
}

// session is one QUIC connection carrying the CONNECT-IP request.
type session struct {
	udp   *net.UDPConn
	tr    *quic.Transport
	conn  *quic.Conn
	req   *quic.Stream
	qsid  []byte // quarter stream ID, prefix of every datagram
	once  sync.Once
	ended chan struct{}
}

func (s *session) close(reason string) {
	s.once.Do(func() {
		_ = s.conn.CloseWithError(0, reason)
		_ = s.tr.Close()
		_ = s.udp.Close()
		close(s.ended)
	})
}

// Start connects to the endpoint and returns once the tunnel carries
// packets, or with the reason it could not connect.
func Start(cfg Config) (*Tunnel, error) {
	if cfg.PrivateKey == nil || cfg.PeerKey == nil {
		return nil, errors.New("masque: missing keys (account not enrolled for MASQUE)")
	}
	if cfg.SNI == "" {
		cfg.SNI = DefaultSNI
	}
	if cfg.ConnectTimeout <= 0 {
		cfg.ConnectTimeout = defaultConnectTimeout
	}
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	vnet, err := wg.NewVNet(cfg.Addresses, cfg.Stack)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &Tunnel{cfg: cfg, log: log, vnet: vnet, ctx: ctx, cancel: cancel,
		done: make(chan struct{}), kick: make(chan struct{}, 1), icmp: make(chan []byte, 16), ep: cfg.Endpoint}
	cctx, ccancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	s, err := t.connect(cctx, cfg.Endpoint)
	ccancel()
	if err != nil {
		cancel()
		vnet.Close()
		return nil, err
	}
	t.sess = s
	safe.Go(log, "masque outbound", t.outbound)
	safe.Go(log, "masque icmp", t.feedICMP)
	safe.Go(log, "masque connection", func() { t.run(s) })
	return t, nil
}

// Endpoint returns the current MASQUE endpoint.
func (t *Tunnel) Endpoint() netip.AddrPort {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ep
}

// SetEndpoint moves the tunnel to another endpoint: the current connection
// is closed and a new one is made right away.
func (t *Tunnel) SetEndpoint(ep netip.AddrPort) error {
	t.mu.Lock()
	t.ep = ep
	s := t.sess
	t.mu.Unlock()
	if s != nil {
		s.close("endpoint changed")
	}
	select {
	case t.kick <- struct{}{}:
	default:
	}
	return nil
}

// DialContext dials through the tunnel.
func (t *Tunnel) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return t.vnet.DialContext(ctx, network, address)
}

// LookupHost resolves a name through the tunnel.
func (t *Tunnel) LookupHost(ctx context.Context, host string) ([]netip.Addr, error) {
	return t.vnet.LookupHost(ctx, host)
}

// ListenPacket returns an unconnected UDP socket inside the tunnel.
func (t *Tunnel) ListenPacket(ipv6 bool) (net.PacketConn, error) {
	return t.vnet.ListenPacket(ipv6)
}

// Stats returns the bytes of IP packets carried and when the current
// connection was established (the MASQUE counterpart of a handshake).
func (t *Tunnel) Stats() wg.Stats {
	st := wg.Stats{RxBytes: t.rx.Load(), TxBytes: t.tx.Load()}
	if ns := t.connectedAt.Load(); ns > 0 {
		st.LastHandshake = time.Unix(0, ns)
	}
	return st
}

// Connected reports whether a QUIC connection is up right now.
func (t *Tunnel) Connected() bool { return t.session() != nil }

// Close tears the tunnel down.
func (t *Tunnel) Close() {
	t.cancel()
	t.mu.Lock()
	s := t.sess
	t.sess = nil
	t.mu.Unlock()
	if s != nil {
		s.close("closing")
	}
	t.vnet.Close()
	select {
	case <-t.done:
	case <-time.After(5 * time.Second):
	}
}

func (t *Tunnel) session() *session {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sess
}

// run keeps a connection up until the tunnel is closed.
func (t *Tunnel) run(s *session) {
	defer close(t.done)
	backoff := time.Second
	for {
		if s != nil {
			t.serve(s)
			t.mu.Lock()
			if t.sess == s {
				t.sess = nil
			}
			t.mu.Unlock()
			s.close("connection lost")
			if t.ctx.Err() != nil {
				return
			}
			t.log.Debug("MASQUE connection ended, reconnecting", "endpoint", t.Endpoint())
		}
		ep := t.Endpoint()
		cctx, cancel := context.WithTimeout(t.ctx, t.cfg.ConnectTimeout)
		ns, err := t.connect(cctx, ep)
		cancel()
		if err != nil {
			if t.ctx.Err() != nil {
				return
			}
			t.log.Debug("MASQUE reconnect failed", "endpoint", ep, "err", err, "retry_in", backoff)
			s = nil
			select {
			case <-time.After(backoff):
			case <-t.kick:
			case <-t.ctx.Done():
				return
			}
			if backoff *= 2; backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}
		backoff = time.Second
		t.mu.Lock()
		if t.ctx.Err() != nil {
			t.mu.Unlock()
			ns.close("closing")
			return
		}
		t.sess = ns
		t.mu.Unlock()
		s = ns
	}
}

// serve delivers datagrams of one connection into the stack until the
// connection or its CONNECT-IP stream ends.
func (t *Tunnel) serve(s *session) {
	safe.Go(t.log, "masque stream", func() {
		// The request stream carries capsules we do not need; its end
		// means the server closed the tunnel.
		buf := make([]byte, 256)
		for {
			if _, err := s.req.Read(buf); err != nil {
				s.close("stream closed")
				return
			}
		}
	})
	want, _, _ := quicvarint.Parse(s.qsid)
	bufs := make([][]byte, 1)
	for {
		d, err := s.conn.ReceiveDatagram(t.ctx)
		if err != nil {
			return
		}
		qsid, n, err := quicvarint.Parse(d)
		if err != nil || qsid != want {
			continue
		}
		ctxID, m, err := quicvarint.Parse(d[n:])
		if err != nil || ctxID != 0 {
			continue // context IDs other than 0 are not used by CONNECT-IP here
		}
		pkt := d[n+m:]
		if len(pkt) == 0 {
			continue
		}
		t.rx.Add(uint64(len(pkt)))
		bufs[0] = pkt
		_, _ = t.vnet.Write(bufs, 0)
	}
}

// outbound sends the stack's packets as datagrams for the tunnel's whole
// life. While reconnecting, packets are dropped (TCP retransmits them).
func (t *Tunnel) outbound() {
	mtu := t.cfg.Stack.MTU
	if mtu <= 0 {
		mtu = 1280
	}
	buf := make([]byte, headroom+mtu+64)
	bufs, sizes := [][]byte{buf}, []int{0}
	for {
		if _, err := t.vnet.Read(bufs, sizes, headroom); err != nil {
			return // stack closed
		}
		n := sizes[0]
		s := t.session()
		if s == nil {
			continue
		}
		pre := len(s.qsid) + 1
		start := headroom - pre
		copy(buf[start:], s.qsid)
		buf[headroom-1] = 0 // context ID 0: a full IP packet
		err := s.conn.SendDatagram(buf[start : headroom+n])
		if err == nil {
			t.tx.Add(uint64(n))
			continue
		}
		var tooLarge *quic.DatagramTooLargeError
		if errors.As(err, &tooLarge) {
			if icmp := packetTooBig(buf[headroom:headroom+n], int(tooLarge.MaxDatagramPayloadSize)-pre); icmp != nil {
				select {
				case t.icmp <- icmp:
					t.tooBig.Add(1)
				default: // plenty queued already; TCP adapts after the first
				}
			}
		}
		// Other errors mean the connection is going away; run reconnects.
	}
}

// feedICMP injects the answers queued by outbound.
func (t *Tunnel) feedICMP() {
	one := make([][]byte, 1)
	for {
		select {
		case p := <-t.icmp:
			one[0] = p
			_, _ = t.vnet.Write(one, 0)
		case <-t.ctx.Done():
			return
		}
	}
}

func (t *Tunnel) quicConfig() *quic.Config {
	ka := t.cfg.Keepalive
	if ka <= 0 {
		ka = 25 * time.Second
	}
	return &quic.Config{
		HandshakeIdleTimeout: 10 * time.Second,
		MaxIdleTimeout:       max(2*ka, 30*time.Second),
		KeepAlivePeriod:      ka,
		EnableDatagrams:      true,
		// The size of the official client's first packet; path MTU
		// discovery grows it from there.
		InitialPacketSize:     1242,
		MaxIncomingStreams:    -1,
		MaxIncomingUniStreams: 8,
		// Only capsules arrive on streams: keep the windows (memory) small.
		InitialStreamReceiveWindow:     32 << 10,
		MaxStreamReceiveWindow:         128 << 10,
		InitialConnectionReceiveWindow: 64 << 10,
		MaxConnectionReceiveWindow:     256 << 10,
	}
}

// clientTLS authenticates with a self-signed certificate of the enrolled key
// and accepts only an endpoint certificate carrying the pinned key.
func clientTLS(priv *ecdsa.PrivateKey, peer *ecdsa.PublicKey, sni string) (*tls.Config, error) {
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(0), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, fmt.Errorf("masque: client certificate: %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv}},
		ServerName:   sni,
		NextProtos:   []string{"h3"},
		MinVersion:   tls.VersionTLS13,
		// The certificate is not issued for the SNI; it is checked against
		// the key from the WARP API instead (VerifyPeerCertificate).
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("masque: endpoint sent no certificate")
			}
			cert, err := x509.ParseCertificate(raw[0])
			if err != nil {
				return err
			}
			if pub, ok := cert.PublicKey.(*ecdsa.PublicKey); !ok || !pub.Equal(peer) {
				return errors.New("masque: endpoint certificate does not carry the key from the WARP API")
			}
			return nil
		},
	}, nil
}

// connect makes a QUIC connection and opens the CONNECT-IP tunnel on it.
func (t *Tunnel) connect(ctx context.Context, ep netip.AddrPort) (*session, error) {
	if !ep.IsValid() {
		return nil, errors.New("masque: no endpoint")
	}
	network := "udp4"
	if ep.Addr().Is6() {
		network = "udp6"
	}
	udp, err := netutil.ListenUDP(network, nil)
	if err != nil {
		return nil, err
	}
	tlsConf, err := clientTLS(t.cfg.PrivateKey, t.cfg.PeerKey, t.cfg.SNI)
	if err != nil {
		udp.Close()
		return nil, err
	}
	// A 20-byte connection ID: with shorter ones the edge occasionally
	// closes the connection with PROTOCOL_VIOLATION.
	tr := &quic.Transport{Conn: udp, ConnectionIDLength: 20}
	conn, err := tr.Dial(ctx, net.UDPAddrFromAddrPort(ep), tlsConf, t.quicConfig())
	if err != nil {
		tr.Close()
		udp.Close()
		return nil, describe(err, ep)
	}
	s := &session{udp: udp, tr: tr, conn: conn, ended: make(chan struct{})}
	fail := func(err error) (*session, error) {
		s.close("connect failed")
		return nil, err
	}
	ctrl, err := conn.OpenUniStream()
	if err != nil {
		return fail(err)
	}
	if _, err := ctrl.Write(controlStream()); err != nil {
		return fail(err)
	}
	req, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return fail(err)
	}
	hdr, err := connectRequest(connectAuthority, connectProtocol)
	if err != nil {
		return fail(err)
	}
	if _, err := req.Write(hdr); err != nil {
		return fail(err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = req.SetReadDeadline(dl)
	}
	status, err := readResponse(quicvarint.NewReader(req))
	_ = req.SetReadDeadline(time.Time{})
	if err != nil {
		return fail(fmt.Errorf("masque: CONNECT-IP response: %w", err))
	}
	if status < 200 || status > 299 {
		hint := ""
		if status == 401 || status == 403 {
			hint = " (the key is not enrolled; LightWarp enrolls it again on the next start)"
		}
		return fail(fmt.Errorf("masque: endpoint refused CONNECT-IP with HTTP %d%s", status, hint))
	}
	s.req = req
	s.qsid = quicvarint.Append(nil, uint64(req.StreamID())/4)
	t.connectedAt.Store(time.Now().UnixNano())
	return s, nil
}

// Probe checks whether a MASQUE edge answers QUIC at ep. No enrolled key is
// needed: the edge sending its certificate (or refusing ours) counts as an
// answer. It returns the time until the answer.
func Probe(ctx context.Context, ep netip.AddrPort, sni string) (time.Duration, error) {
	if sni == "" {
		sni = DefaultSNI
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return 0, err
	}
	tlsConf, err := clientTLS(key, &key.PublicKey, sni)
	if err != nil {
		return 0, err
	}
	var answered atomic.Int64
	start := time.Now()
	tlsConf.VerifyPeerCertificate = func([][]byte, [][]*x509.Certificate) error {
		answered.CompareAndSwap(0, int64(time.Since(start)))
		return nil
	}
	network := "udp4"
	if ep.Addr().Is6() {
		network = "udp6"
	}
	udp, err := netutil.ListenUDP(network, nil)
	if err != nil {
		return 0, err
	}
	defer udp.Close()
	tr := &quic.Transport{Conn: udp, ConnectionIDLength: 20}
	defer tr.Close()
	conn, err := tr.Dial(ctx, net.UDPAddrFromAddrPort(ep), tlsConf, &quic.Config{HandshakeIdleTimeout: 10 * time.Second, InitialPacketSize: 1242})
	if err == nil {
		_ = conn.CloseWithError(0, "probe")
		return time.Since(start), nil
	}
	if d := answered.Load(); d > 0 {
		return time.Duration(d), nil
	}
	var te *quic.TransportError
	var ae *quic.ApplicationError
	if errors.As(err, &te) && te.Remote || errors.As(err, &ae) && ae.Remote {
		return time.Since(start), nil // refused us, but it is there
	}
	return 0, describe(err, ep)
}

// describe turns QUIC dial errors into something a user can act on.
func describe(err error, ep netip.AddrPort) error {
	var idle *quic.IdleTimeoutError
	var hs *quic.HandshakeTimeoutError
	switch {
	case errors.As(err, &hs), errors.As(err, &idle), errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("masque: no answer from %s (UDP to this port may be blocked): %w", ep, err)
	case strings.Contains(err.Error(), "does not carry the key"):
		return fmt.Errorf("masque: %s is not the WARP edge the account was enrolled with: %w", ep, err)
	}
	return fmt.Errorf("masque: connect %s: %w", ep, err)
}
