package fakewarp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/quic-go/quicvarint"

	"github.com/iprodev/LightWarp/internal/warp"
	"github.com/iprodev/LightWarp/internal/wg"
)

// MasqueServer is a local stand-in for the WARP MASQUE edge: quic-go's
// HTTP/3 server accepting CONNECT-IP ("cf-connect-ip") from enrolled client
// keys, routing their packets to a TCP/IP stack that serves the same pages
// as Server (/cdn-cgi/trace, /whoami, /blob).
type MasqueServer struct {
	Port     uint16
	Key      *ecdsa.PrivateKey // the edge's key, pinned by clients
	KeyPEM   string            // what the API hands out as the peer key
	Accounts []*warp.Account   // enrolled accounts created by StartMasque

	// Connects counts accepted CONNECT-IP requests; Refused those rejected.
	Connects atomic.Int32
	Refused  atomic.Int32

	vnet *wg.VNet
	h3   *http3.Server
	udp  net.PacketConn
	http *http.Server

	mu       sync.Mutex
	enrolled map[string]netip.Addr // client key (PKIX DER) -> tunnel IPv4
	sessions map[netip.Addr]*masqueSession
	exitIPs  map[string]string
	ips      int
}

type masqueSession struct {
	str    *http3.Stream
	cancel func()
}

// StartMasque starts the edge with n enrolled accounts.
func StartMasque(n int) (*MasqueServer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	pub, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	m := &MasqueServer{
		Key:      key,
		KeyPEM:   string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})),
		enrolled: map[string]netip.Addr{},
		sessions: map[netip.Addr]*masqueSession{},
		exitIPs:  map[string]string{},
	}
	if m.vnet, err = wg.NewVNet([]netip.Addr{netip.MustParseAddr(ServerIP)}, wg.StackOptions{MTU: 1280}); err != nil {
		return nil, err
	}
	if m.http, err = serveInside(m.vnet, m.exitIPFor); err != nil {
		return nil, err
	}
	for i := 0; i < n; i++ {
		a, err := m.NewAccount()
		if err != nil {
			return nil, err
		}
		a.ID = fmt.Sprintf("fake-masque-%04d", i+1)
		m.Accounts = append(m.Accounts, a)
	}

	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	tlsConf := &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		ClientAuth:   tls.RequireAnyClientCert,
		NextProtos:   []string{http3.NextProtoH3},
	}
	if m.udp, err = net.ListenPacket("udp4", "127.0.0.1:0"); err != nil {
		return nil, err
	}
	m.Port = uint16(m.udp.LocalAddr().(*net.UDPAddr).Port)
	m.h3 = &http3.Server{
		Handler:         http.HandlerFunc(m.handle),
		EnableDatagrams: true,
		TLSConfig:       tlsConf,
		QUICConfig:      &quic.Config{EnableDatagrams: true, MaxIdleTimeout: time.Minute, InitialPacketSize: 1452},
	}
	go m.h3.Serve(m.udp)
	go m.route()
	return m, nil
}

// NewAccount creates an account enrolled on this edge.
func (m *MasqueServer) NewAccount() (*warp.Account, error) {
	wgKey, err := warp.NewPrivateKey()
	if err != nil {
		return nil, err
	}
	priv, enc, _, err := warp.NewMasqueKey()
	if err != nil {
		return nil, err
	}
	ip := m.nextIP()
	m.Enroll(&priv.PublicKey, ip)
	return &warp.Account{
		ID: "fake-masque-" + ip.String(), PrivateKey: wgKey, PeerKey: wgKey.Public(), AddressV4: ip.String(),
		Tunnel: warp.TunnelMASQUE, MasqueKey: enc, MasquePeerKey: m.KeyPEM,
		Source: "imported", AccountType: "free", CreatedAt: time.Now().UTC(),
	}, nil
}

func (m *MasqueServer) nextIP() netip.Addr {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.ips
	m.ips++
	return netip.AddrFrom4([4]byte{10, 98, byte(1 + n/250), byte(2 + n%250)})
}

// Enroll accepts a client key for a tunnel address (what the API does when
// a device switches to MASQUE).
func (m *MasqueServer) Enroll(pub *ecdsa.PublicKey, tunnelIP netip.Addr) {
	der, _ := x509.MarshalPKIXPublicKey(pub)
	m.mu.Lock()
	m.enrolled[string(der)] = tunnelIP
	m.mu.Unlock()
}

// Unenroll forgets every key of a tunnel address.
func (m *MasqueServer) Unenroll(tunnelIP netip.Addr) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, ip := range m.enrolled {
		if ip == tunnelIP {
			delete(m.enrolled, k)
		}
	}
}

// SetExitIP makes /cdn-cgi/trace report exitIP for a tunnel address.
func (m *MasqueServer) SetExitIP(tunnelIP, exitIP string) {
	m.mu.Lock()
	m.exitIPs[tunnelIP] = exitIP
	m.mu.Unlock()
}

func (m *MasqueServer) exitIPFor(tunnelIP string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ip, ok := m.exitIPs[tunnelIP]; ok {
		return ip
	}
	return tunnelIP
}

// DropAll ends every tunnel (clients must reconnect).
func (m *MasqueServer) DropAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		s.cancel()
	}
}

// Sessions is the number of tunnels connected right now.
func (m *MasqueServer) Sessions() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// Endpoint is the UDP address clients connect to.
func (m *MasqueServer) Endpoint() string { return fmt.Sprintf("127.0.0.1:%d", m.Port) }

// TraceURL is a health-check URL served inside the tunnel.
func (m *MasqueServer) TraceURL() string { return "http://" + ServerIP + "/cdn-cgi/trace" }

// Close stops the edge.
func (m *MasqueServer) Close() {
	m.DropAll()
	_ = m.h3.Close()
	_ = m.udp.Close()
	_ = m.http.Close()
	_ = m.vnet.Close()
}

func (m *MasqueServer) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect || r.Proto != "cf-connect-ip" || r.Header.Get("Capsule-Protocol") != "?1" {
		m.Refused.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		m.Refused.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	der, _ := x509.MarshalPKIXPublicKey(r.TLS.PeerCertificates[0].PublicKey)
	m.mu.Lock()
	ip, ok := m.enrolled[string(der)]
	m.mu.Unlock()
	if !ok {
		m.Refused.Add(1)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.(http.Flusher).Flush()
	str := w.(http3.HTTPStreamer).HTTPStream()
	// ADDRESS_ASSIGN capsule, as the real edge sends one.
	a4 := ip.As4()
	capsule := []byte{0, 4, a4[0], a4[1], a4[2], a4[3], 32}
	_ = http3.WriteCapsule(quicvarint.NewWriter(str), 0x01, capsule)

	ctx, cancel := context.WithCancel(r.Context())
	sess := &masqueSession{str: str, cancel: cancel}
	m.mu.Lock()
	if old := m.sessions[ip]; old != nil {
		old.cancel()
	}
	m.sessions[ip] = sess
	m.mu.Unlock()
	m.Connects.Add(1)
	defer func() {
		m.mu.Lock()
		if m.sessions[ip] == sess {
			delete(m.sessions, ip)
		}
		m.mu.Unlock()
		str.CancelRead(0)
		str.Close()
	}()
	bufs := make([][]byte, 1)
	for {
		d, err := str.ReceiveDatagram(ctx)
		if err != nil {
			return
		}
		ctxID, n, err := quicvarint.Parse(d)
		if err != nil || ctxID != 0 || len(d) <= n {
			continue
		}
		pkt := d[n:]
		if src, ok := srcIP(pkt); !ok || src != ip {
			continue // a client may only send from its own address
		}
		bufs[0] = pkt
		_, _ = m.vnet.Write(bufs, 0)
	}
}

// route sends the edge stack's packets to the tunnel that owns the
// destination address.
func (m *MasqueServer) route() {
	buf := make([]byte, 2048)
	bufs, sizes := [][]byte{buf}, []int{0}
	for {
		if _, err := m.vnet.Read(bufs, sizes, 1); err != nil {
			return
		}
		pkt := buf[1 : 1+sizes[0]]
		dst, ok := dstIP(pkt)
		if !ok {
			continue
		}
		m.mu.Lock()
		s := m.sessions[dst]
		m.mu.Unlock()
		if s == nil {
			continue
		}
		buf[0] = 0 // context ID
		_ = s.str.SendDatagram(buf[:1+sizes[0]])
	}
}

func srcIP(pkt []byte) (netip.Addr, bool) {
	if len(pkt) >= 20 && pkt[0]>>4 == 4 {
		return netip.AddrFrom4([4]byte(pkt[12:16])), true
	}
	return netip.Addr{}, false
}

func dstIP(pkt []byte) (netip.Addr, bool) {
	if len(pkt) >= 20 && pkt[0]>>4 == 4 {
		return netip.AddrFrom4([4]byte(pkt[16:20])), true
	}
	return netip.Addr{}, false
}
