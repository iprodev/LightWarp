package wg

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/LightWarp/third_party/wireguard-go/device"
)

// TunnelConfig describes one WireGuard tunnel.
type TunnelConfig struct {
	PrivateKey  [32]byte
	PeerKey     [32]byte
	Addresses   []netip.Addr
	Endpoint    netip.AddrPort // may be zero for a pure responder (tests)
	ListenPort  uint16         // 0 = random
	Reserved    [3]byte
	UseReserved bool
	Keepalive   time.Duration
	Noise       NoiseConfig
	Stack       StackOptions
	Logger      *slog.Logger
}

// Tunnel is a running userspace WireGuard tunnel with its own TCP/IP stack.
type Tunnel struct {
	cfg  TunnelConfig
	dev  *device.Device
	vnet *VNet
	mu   sync.Mutex
	ep   netip.AddrPort
}

// Stats are read from wireguard-go's UAPI.
type Stats struct {
	RxBytes       uint64
	TxBytes       uint64
	LastHandshake time.Time
}

func hex32(b [32]byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 64)
	for i, c := range b {
		out[i*2] = digits[c>>4]
		out[i*2+1] = digits[c&0xf]
	}
	return string(out)
}

// Start brings the tunnel up. The handshake happens lazily on first traffic
// (or immediately when keepalive is enabled).
func Start(cfg TunnelConfig) (*Tunnel, error) {
	vnet, err := NewVNet(cfg.Addresses, cfg.Stack)
	if err != nil {
		return nil, err
	}
	bind := NewLightBind(cfg.Reserved, cfg.UseReserved, cfg.Noise)
	logger := &device.Logger{Verbosef: device.DiscardLogf, Errorf: device.DiscardLogf}
	if cfg.Logger != nil {
		l := cfg.Logger
		logger.Errorf = func(format string, args ...any) { l.Debug(fmt.Sprintf(format, args...)) }
	}
	dev := device.NewDevice(vnet, bind, logger)

	var b strings.Builder
	fmt.Fprintf(&b, "private_key=%s\n", hex32(cfg.PrivateKey))
	if cfg.ListenPort != 0 {
		fmt.Fprintf(&b, "listen_port=%d\n", cfg.ListenPort)
	}
	fmt.Fprintf(&b, "replace_peers=true\npublic_key=%s\n", hex32(cfg.PeerKey))
	if cfg.Endpoint.IsValid() {
		fmt.Fprintf(&b, "endpoint=%s\n", cfg.Endpoint)
	}
	b.WriteString("allowed_ip=0.0.0.0/0\nallowed_ip=::/0\n")
	if cfg.Keepalive > 0 {
		fmt.Fprintf(&b, "persistent_keepalive_interval=%d\n", int(cfg.Keepalive/time.Second))
	}
	if err := dev.IpcSet(b.String()); err != nil {
		dev.Close()
		return nil, fmt.Errorf("configure device: %w", err)
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return nil, fmt.Errorf("device up: %w", err)
	}
	return &Tunnel{cfg: cfg, dev: dev, vnet: vnet, ep: cfg.Endpoint}, nil
}

// Endpoint returns the current WireGuard endpoint.
func (t *Tunnel) Endpoint() netip.AddrPort {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ep
}

// SetEndpoint switches the WireGuard endpoint in place (no rebuild).
func (t *Tunnel) SetEndpoint(ep netip.AddrPort) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	cmd := fmt.Sprintf("public_key=%s\nupdate_only=true\nendpoint=%s\n", hex32(t.cfg.PeerKey), ep)
	if err := t.dev.IpcSet(cmd); err != nil {
		return err
	}
	t.ep = ep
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

// Stats returns transfer counters and the last handshake time.
func (t *Tunnel) Stats() Stats {
	var st Stats
	raw, err := t.dev.IpcGet()
	if err != nil {
		return st
	}
	var sec, nsec int64
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "rx_bytes":
			st.RxBytes, _ = strconv.ParseUint(v, 10, 64)
		case "tx_bytes":
			st.TxBytes, _ = strconv.ParseUint(v, 10, 64)
		case "last_handshake_time_sec":
			sec, _ = strconv.ParseInt(v, 10, 64)
		case "last_handshake_time_nsec":
			nsec, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	if sec > 0 || nsec > 0 {
		st.LastHandshake = time.Unix(sec, nsec)
	}
	return st
}

// Close tears the tunnel down.
func (t *Tunnel) Close() {
	t.dev.Close() // also closes the VNet
}

// VNet exposes the tunnel's network stack.
func (t *Tunnel) VNet() *VNet { return t.vnet }

// SetMaxWorkers caps the encryption/decryption/handshake goroutines each
// tunnel starts (0 = one per CPU core). Applies to tunnels started later.
func SetMaxWorkers(n int) { device.SetMaxWorkers(n) }
