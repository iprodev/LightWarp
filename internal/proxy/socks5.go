package proxy

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/iprodev/LightWarp/internal/safe"
)

const (
	socksVer5 = 5

	cmdConnect   = 1
	cmdBind      = 2
	cmdAssociate = 3

	atypIPv4   = 1
	atypDomain = 3
	atypIPv6   = 4

	repSuccess          = 0
	repGeneralFailure   = 1
	repNetUnreachable   = 3
	repHostUnreachable  = 4
	repConnRefused      = 5
	repTTLExpired       = 6
	repCmdNotSupported  = 7
	repAddrNotSupported = 8
)

// SOCKS5 is a SOCKS5 server (CONNECT and UDP ASSOCIATE, RFC 1928/1929).
type SOCKS5 struct {
	Pick Picker
	Log  *slog.Logger
	// Guard holds the credentials, limits and timeouts shared by all
	// front-ends (nil = no authentication, no limits).
	Guard *Guard
}

// Serve accepts connections until ln is closed.
func (s *SOCKS5) Serve(ln net.Listener) error {
	return serve(ln, s.Log, s.Guard, s.handle)
}

func (s *SOCKS5) handle(c net.Conn, set *Settings) {
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))
	if err := s.negotiate(c, set.Auth); err != nil {
		return
	}
	cmd, target, err := readRequest(c)
	if err != nil {
		var se socksErr
		if errors.As(err, &se) {
			writeReply(c, byte(se), nil)
		}
		return
	}
	switch cmd {
	case cmdConnect:
		s.connect(c, target, set)
	case cmdAssociate:
		s.associate(c, set)
	default:
		writeReply(c, repCmdNotSupported, nil)
	}
}

func (s *SOCKS5) negotiate(c net.Conn, auth Auth) error {
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return err
	}
	if hdr[0] != socksVer5 {
		return errors.New("not SOCKS5")
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return err
	}
	want := byte(0x00)
	if auth.Enabled() {
		want = 0x02
	}
	found := false
	for _, m := range methods {
		if m == want {
			found = true
			break
		}
	}
	if !found {
		_, _ = c.Write([]byte{socksVer5, 0xFF})
		return errors.New("no acceptable auth method")
	}
	if _, err := c.Write([]byte{socksVer5, want}); err != nil {
		return err
	}
	if want != 0x02 {
		return nil
	}
	// RFC 1929 username/password.
	var v [2]byte
	if _, err := io.ReadFull(c, v[:]); err != nil {
		return err
	}
	user := make([]byte, v[1])
	if _, err := io.ReadFull(c, user); err != nil {
		return err
	}
	var pl [1]byte
	if _, err := io.ReadFull(c, pl[:]); err != nil {
		return err
	}
	pass := make([]byte, pl[0])
	if _, err := io.ReadFull(c, pass); err != nil {
		return err
	}
	if !auth.Check(string(user), string(pass)) {
		_, _ = c.Write([]byte{0x01, 0x01})
		s.loginFailed(c.RemoteAddr())
		return errors.New("bad credentials")
	}
	s.Guard.LoginOK(c.RemoteAddr())
	_, err := c.Write([]byte{0x01, 0x00})
	return err
}

type socksErr byte

func (e socksErr) Error() string { return "socks error " + strconv.Itoa(int(e)) }

// target is a SOCKS destination: either Addr or Host is set.
type target struct {
	Addr netip.Addr
	Host string
	Port uint16
}

func (t target) String() string {
	if t.Host != "" {
		return net.JoinHostPort(t.Host, strconv.Itoa(int(t.Port)))
	}
	return netip.AddrPortFrom(t.Addr, t.Port).String()
}

func readAddr(r io.Reader, atyp byte) (target, error) {
	var t target
	switch atyp {
	case atypIPv4:
		var b [4]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return t, err
		}
		t.Addr = netip.AddrFrom4(b)
	case atypIPv6:
		var b [16]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return t, err
		}
		t.Addr = netip.AddrFrom16(b).Unmap()
	case atypDomain:
		var l [1]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return t, err
		}
		host := make([]byte, l[0])
		if _, err := io.ReadFull(r, host); err != nil {
			return t, err
		}
		t.Host = string(host)
		if ip, err := netip.ParseAddr(t.Host); err == nil {
			t.Addr, t.Host = ip.Unmap(), ""
		}
	default:
		return t, socksErr(repAddrNotSupported)
	}
	var p [2]byte
	if _, err := io.ReadFull(r, p[:]); err != nil {
		return t, err
	}
	t.Port = binary.BigEndian.Uint16(p[:])
	return t, nil
}

func readRequest(c net.Conn) (byte, target, error) {
	var h [4]byte
	if _, err := io.ReadFull(c, h[:]); err != nil {
		return 0, target{}, err
	}
	if h[0] != socksVer5 {
		return 0, target{}, errors.New("bad version")
	}
	t, err := readAddr(c, h[3])
	return h[1], t, err
}

func appendAddr(b []byte, ap netip.AddrPort) []byte {
	ip := ap.Addr().Unmap()
	if ip.Is4() {
		b = append(b, atypIPv4)
		a := ip.As4()
		b = append(b, a[:]...)
	} else {
		b = append(b, atypIPv6)
		a := ip.As16()
		b = append(b, a[:]...)
	}
	return binary.BigEndian.AppendUint16(b, ap.Port())
}

func writeReply(c net.Conn, rep byte, bound *netip.AddrPort) {
	b := []byte{socksVer5, rep, 0}
	if bound != nil && bound.IsValid() {
		b = appendAddr(b, *bound)
	} else {
		b = append(b, atypIPv4, 0, 0, 0, 0, 0, 0)
	}
	_, _ = c.Write(b)
}

func replyCode(err error) byte {
	var ne net.Error
	switch {
	case errors.Is(err, ErrNoEgress):
		return repNetUnreachable
	case errors.Is(err, syscall.ECONNREFUSED), isRefused(err):
		return repConnRefused
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded),
		errors.As(err, &ne) && ne.Timeout():
		return repTTLExpired
	case errors.Is(err, syscall.ENETUNREACH):
		return repNetUnreachable
	case errors.Is(err, syscall.EHOSTUNREACH):
		return repHostUnreachable
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return repHostUnreachable
	}
	return repGeneralFailure
}

// gVisor reports refusals as plain strings, not syscall errors.
func isRefused(err error) bool {
	return err != nil && containsFold(err.Error(), "connection was refused")
}

func containsFold(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		match := true
		for j := 0; j < len(sub); j++ {
			a, b := s[i+j], sub[j]
			if 'A' <= a && a <= 'Z' {
				a += 'a' - 'A'
			}
			if a != b {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func (s *SOCKS5) loginFailed(client net.Addr) {
	if banned, until := s.Guard.LoginFailed(client); banned {
		s.Log.Warn("client banned after repeated wrong proxy logins (auth.max_failures)", "client", clientKey(client), "until", until.Format(time.RFC3339))
	}
}

func (s *SOCKS5) connect(c net.Conn, t target, set *Settings) {
	d, done, err := s.Pick(c.RemoteAddr())
	if err != nil {
		writeReply(c, replyCode(err), nil)
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	up, err := d.DialContext(ctx, "tcp", t.String())
	cancel()
	if err != nil {
		s.Log.Debug("socks connect failed", "target", t.String(), "err", err)
		writeReply(c, replyCode(err), nil)
		return
	}
	var bound netip.AddrPort
	if la, ok := up.LocalAddr().(*net.TCPAddr); ok {
		bound = la.AddrPort()
	}
	writeReply(c, repSuccess, &bound)
	_ = c.SetDeadline(time.Time{})
	relay(c, up, set.IdleTimeout)
}

// --- UDP ASSOCIATE -----------------------------------------------------------

func (s *SOCKS5) associate(c net.Conn, set *Settings) {
	d, done, err := s.Pick(c.RemoteAddr())
	if err != nil {
		writeReply(c, replyCode(err), nil)
		return
	}
	defer done()

	localIP := c.LocalAddr().(*net.TCPAddr).AddrPort().Addr()
	clientIP := c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
	uc, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(localIP, 0)))
	if err != nil {
		writeReply(c, repGeneralFailure, nil)
		return
	}
	bound := netip.AddrPortFrom(localIP.Unmap(), uint16(uc.LocalAddr().(*net.UDPAddr).Port))
	writeReply(c, repSuccess, &bound)
	_ = c.SetDeadline(time.Time{})

	a := &udpAssoc{dialer: d, client: uc, clientIP: clientIP, log: s.Log, idle: set.IdleTimeout}
	a.touch()
	safe.Go(s.Log, "udp associate", func() {
		// The association lives as long as the control connection.
		_, _ = io.Copy(io.Discard, c)
		a.close()
	})
	a.run()
	c.Close()
}

type udpAssoc struct {
	dialer   Dialer
	client   *net.UDPConn
	clientIP netip.Addr
	log      *slog.Logger

	idle time.Duration
	last atomic.Int64 // unix nanos of the last datagram in either direction

	mu         sync.Mutex
	clientAddr netip.AddrPort
	remote4    net.PacketConn
	remote6    net.PacketConn
	closed     bool
}

func (a *udpAssoc) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	a.client.Close()
	if a.remote4 != nil {
		a.remote4.Close()
	}
	if a.remote6 != nil {
		a.remote6.Close()
	}
}

func (a *udpAssoc) remote(v6 bool) (net.PacketConn, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil, net.ErrClosed
	}
	pc := a.remote4
	if v6 {
		pc = a.remote6
	}
	if pc != nil {
		return pc, nil
	}
	pc, err := a.dialer.ListenPacket(v6)
	if err != nil {
		return nil, err
	}
	if v6 {
		a.remote6 = pc
	} else {
		a.remote4 = pc
	}
	safe.Go(a.log, "udp associate", func() { a.fromRemote(pc) })
	return pc, nil
}

func (a *udpAssoc) touch() { a.last.Store(time.Now().UnixNano()) }

// udpBufSize bounds one datagram. Tunnel MTU is 1280, so real traffic
// (DNS, QUIC, games) is far smaller; bigger datagrams are dropped.
const udpBufSize = 8 << 10

var udpBufPool = sync.Pool{New: func() any { b := make([]byte, udpBufSize); return &b }}

// run forwards client datagrams into the tunnel.
func (a *udpAssoc) run() {
	defer a.close()
	bp := udpBufPool.Get().(*[]byte)
	defer udpBufPool.Put(bp)
	buf := *bp
	for {
		if a.idle > 0 {
			_ = a.client.SetReadDeadline(time.Now().Add(a.idle))
		}
		n, from, err := a.client.ReadFromUDPAddrPort(buf)
		if err != nil {
			if a.idle > 0 && isTimeout(err) && time.Since(time.Unix(0, a.last.Load())) < a.idle {
				continue
			}
			return
		}
		if n == len(buf) {
			continue // probably truncated
		}
		a.touch()
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		if from.Addr() != a.clientIP {
			continue // only the client that opened the association may use it
		}
		a.mu.Lock()
		if !a.clientAddr.IsValid() {
			a.clientAddr = from
		}
		ok := a.clientAddr == from
		a.mu.Unlock()
		if !ok || n < 4 || buf[2] != 0 { // fragmentation is not supported
			continue
		}
		t, err := readAddr(&byteReader{b: buf[4:n]}, buf[3])
		if err != nil {
			continue
		}
		hdrLen := 4 + addrLen(buf[3], buf[4]) + 2
		if hdrLen > n {
			continue
		}
		payload := buf[hdrLen:n]
		ip := t.Addr
		if t.Host != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			ips, err := a.dialer.LookupHost(ctx, t.Host)
			cancel()
			if err != nil || len(ips) == 0 {
				continue
			}
			ip = ips[0]
		}
		pc, err := a.remote(ip.Is6())
		if err != nil {
			a.log.Debug("udp associate: no tunnel socket", "err", err)
			continue
		}
		_, _ = pc.WriteTo(payload, net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, t.Port)))
	}
}

// fromRemote forwards tunnel datagrams back to the client.
func (a *udpAssoc) fromRemote(pc net.PacketConn) {
	bp := udpBufPool.Get().(*[]byte)
	defer udpBufPool.Put(bp)
	buf := *bp
	for {
		n, from, err := pc.ReadFrom(buf[22:])
		if err != nil {
			return
		}
		if n == len(buf)-22 {
			continue // probably truncated
		}
		a.touch()
		ua, ok := from.(*net.UDPAddr)
		if !ok {
			continue
		}
		ap := ua.AddrPort()
		ap = netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())
		hdr := appendAddr([]byte{0, 0, 0}, ap)
		start := 22 - len(hdr)
		copy(buf[start:], hdr)
		a.mu.Lock()
		dst := a.clientAddr
		a.mu.Unlock()
		if dst.IsValid() {
			_, _ = a.client.WriteToUDPAddrPort(buf[start:22+n], dst)
		}
	}
}

func addrLen(atyp, first byte) int {
	switch atyp {
	case atypIPv4:
		return 4
	case atypIPv6:
		return 16
	default:
		return 1 + int(first)
	}
}

type byteReader struct{ b []byte }

func (r *byteReader) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}
