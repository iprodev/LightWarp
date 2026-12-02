package wg

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/iprodev/LightWarp/third_party/wireguard-go/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/icmp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
)

// IPPreference controls which address family is used for hostnames.
type IPPreference int

const (
	PreferIPv4 IPPreference = iota // IPv4 first, IPv6 fallback
	OnlyIPv4                       // never use IPv6
	PreferIPv6                     // IPv6 first, IPv4 fallback
	OnlyIPv6                       // never use IPv4
)

// ParseIPPreference parses auto|ipv4|ipv6|ipv4-only|ipv6-only.
func ParseIPPreference(s string) (IPPreference, error) {
	switch s {
	case "", "auto", "prefer-ipv4", "prefer_ipv4":
		return PreferIPv4, nil
	case "ipv4", "ipv4-only", "ipv4_only":
		return OnlyIPv4, nil
	case "ipv6", "prefer-ipv6", "prefer_ipv6":
		return PreferIPv6, nil
	case "ipv6-only", "ipv6_only":
		return OnlyIPv6, nil
	}
	return 0, fmt.Errorf("unknown ip_preference %q (auto, ipv4, ipv6, ipv6-only)", s)
}

// StackOptions tunes the userspace TCP/IP stack.
type StackOptions struct {
	MTU int
	// TCPBufferMax caps the per-connection TCP send and receive buffers.
	// Buffers start small and grow with receive-buffer auto-tuning, so idle
	// connections stay cheap; the cap bounds the worst case.
	TCPBufferMax int
	DNS          []netip.Addr
	Preference   IPPreference
}

// VNet is a gVisor network stack wired to wireguard-go as a tun.Device.
type VNet struct {
	ep       *channel.Endpoint
	stack    *stack.Stack
	events   chan tun.Event
	notify   *channel.NotificationHandle
	incoming chan *buffer.View
	mtu      int
	hasV4    bool
	hasV6    bool
	pref     IPPreference
	dns      []netip.Addr
	resolver *net.Resolver
	closing  chan struct{}
	once     sync.Once

	cacheMu sync.Mutex
	cache   map[string]dnsEntry
}

type dnsEntry struct {
	addrs []netip.Addr
	exp   time.Time
}

const (
	dnsCacheTTL  = 2 * time.Minute
	dnsCacheSize = 256
)

// NewVNet creates the stack with the tunnel addresses assigned.
func NewVNet(addrs []netip.Addr, opt StackOptions) (*VNet, error) {
	if opt.MTU <= 0 {
		opt.MTU = 1280
	}
	if opt.TCPBufferMax < tcp.MinBufferSize {
		opt.TCPBufferMax = tcp.MaxBufferSize
	}
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol, icmp.NewProtocol4, icmp.NewProtocol6},
		HandleLocal:        true,
	})
	v := &VNet{
		ep:       channel.New(256, uint32(opt.MTU), ""),
		stack:    s,
		events:   make(chan tun.Event, 4),
		incoming: make(chan *buffer.View),
		mtu:      opt.MTU,
		pref:     opt.Preference,
		dns:      opt.DNS,
		closing:  make(chan struct{}),
		cache:    make(map[string]dnsEntry),
	}

	def := 128 << 10
	if def > opt.TCPBufferMax {
		def = opt.TCPBufferMax
	}
	sack := tcpip.TCPSACKEnabled(true)
	moderate := tcpip.TCPModerateReceiveBufferOption(true)
	rcv := tcpip.TCPReceiveBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: def, Max: opt.TCPBufferMax}
	snd := tcpip.TCPSendBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: def, Max: opt.TCPBufferMax}
	for _, o := range []tcpip.SettableTransportProtocolOption{&sack, &moderate, &rcv, &snd} {
		if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, o); err != nil {
			return nil, fmt.Errorf("gvisor option %T: %v", o, err)
		}
	}

	v.notify = v.ep.AddNotify(v)
	if err := s.CreateNIC(1, v.ep); err != nil {
		return nil, fmt.Errorf("CreateNIC: %v", err)
	}
	for _, ip := range addrs {
		proto := ipv4.ProtocolNumber
		if ip.Is6() {
			proto = ipv6.ProtocolNumber
		}
		pa := tcpip.ProtocolAddress{Protocol: proto, AddressWithPrefix: tcpip.AddrFromSlice(ip.AsSlice()).WithPrefix()}
		if err := s.AddProtocolAddress(1, pa, stack.AddressProperties{}); err != nil {
			return nil, fmt.Errorf("AddProtocolAddress(%v): %v", ip, err)
		}
		if ip.Is4() {
			v.hasV4 = true
		} else {
			v.hasV6 = true
		}
	}
	if v.hasV4 {
		s.AddRoute(tcpip.Route{Destination: header.IPv4EmptySubnet, NIC: 1})
	}
	if v.hasV6 {
		s.AddRoute(tcpip.Route{Destination: header.IPv6EmptySubnet, NIC: 1})
	}
	v.resolver = &net.Resolver{PreferGo: true, Dial: v.dialDNS}
	v.events <- tun.EventUp
	return v, nil
}

// --- tun.Device ------------------------------------------------------------

func (v *VNet) File() *os.File           { return nil }
func (v *VNet) Name() (string, error)    { return "lightwarp", nil }
func (v *VNet) Events() <-chan tun.Event { return v.events }
func (v *VNet) MTU() (int, error)        { return v.mtu, nil }
func (v *VNet) BatchSize() int           { return 1 }

func (v *VNet) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	var view *buffer.View
	select {
	case view = <-v.incoming:
	case <-v.closing:
		return 0, os.ErrClosed
	}
	n, err := view.Read(bufs[0][offset:])
	view.Release()
	if err != nil {
		return 0, err
	}
	sizes[0] = n
	return 1, nil
}

func (v *VNet) Write(bufs [][]byte, offset int) (int, error) {
	for _, b := range bufs {
		pkt := b[offset:]
		if len(pkt) == 0 {
			continue
		}
		pb := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(pkt)})
		switch pkt[0] >> 4 {
		case 4:
			v.ep.InjectInbound(header.IPv4ProtocolNumber, pb)
		case 6:
			v.ep.InjectInbound(header.IPv6ProtocolNumber, pb)
		default:
			pb.DecRef()
			return 0, syscall.EAFNOSUPPORT
		}
		pb.DecRef()
	}
	return len(bufs), nil
}

// WriteNotify is called by the channel endpoint when the stack emits a packet.
func (v *VNet) WriteNotify() {
	pkt := v.ep.Read()
	if pkt == nil {
		return
	}
	view := pkt.ToView()
	pkt.DecRef()
	select {
	case v.incoming <- view:
	case <-v.closing:
		view.Release()
	}
}

func (v *VNet) Close() error {
	v.once.Do(func() {
		close(v.closing)
		v.stack.RemoveNIC(1)
		v.stack.Close()
		v.ep.RemoveNotify(v.notify)
		v.ep.Close()
		close(v.events)
	})
	return nil
}

// --- dialing ---------------------------------------------------------------

func fullAddr(ap netip.AddrPort) (tcpip.FullAddress, tcpip.NetworkProtocolNumber) {
	pn := ipv4.ProtocolNumber
	if ap.Addr().Is6() {
		pn = ipv6.ProtocolNumber
	}
	return tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFromSlice(ap.Addr().AsSlice()), Port: ap.Port()}, pn
}

func (v *VNet) usable(ip netip.Addr) bool {
	if ip.Is4() {
		return v.hasV4 && v.pref != OnlyIPv6
	}
	return v.hasV6 && v.pref != OnlyIPv4
}

// DialAddr dials an IP endpoint inside the tunnel.
func (v *VNet) DialAddr(ctx context.Context, network string, ap netip.AddrPort) (net.Conn, error) {
	ap = netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())
	if !v.usable(ap.Addr()) {
		return nil, &net.OpError{Op: "dial", Net: network, Err: errors.New("address family not available in tunnel")}
	}
	fa, pn := fullAddr(ap)
	switch network {
	case "tcp", "tcp4", "tcp6":
		return gonet.DialContextTCP(ctx, v.stack, fa, pn)
	case "udp", "udp4", "udp6":
		return gonet.DialUDP(v.stack, nil, &fa, pn)
	}
	return nil, fmt.Errorf("unsupported network %q", network)
}

// DialContext dials host:port inside the tunnel, resolving names through the
// tunnel's DNS servers.
func (v *VNet) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil {
		p, lerr := net.LookupPort(network, portStr)
		if lerr != nil {
			return nil, err
		}
		port = uint64(p)
	}
	ips, err := v.LookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for i, ip := range ips {
		dctx := ctx
		var cancel context.CancelFunc
		if len(ips)-i > 1 {
			// Leave time for the fallback address.
			dctx, cancel = context.WithTimeout(ctx, 6*time.Second)
		}
		c, err := v.DialAddr(dctx, network, netip.AddrPortFrom(ip, uint16(port)))
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return c, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

// ListenPacket opens an unconnected UDP socket of the given family.
func (v *VNet) ListenPacket(ipv6Family bool) (net.PacketConn, error) {
	if ipv6Family && !v.hasV6 || !ipv6Family && !v.hasV4 {
		return nil, errors.New("address family not available in tunnel")
	}
	pn := ipv4.ProtocolNumber
	if ipv6Family {
		pn = ipv6.ProtocolNumber
	}
	return gonet.DialUDP(v.stack, &tcpip.FullAddress{NIC: 1}, nil, pn)
}

// ListenTCP listens on a port of the tunnel address (used by tests and for
// serving inside the tunnel).
func (v *VNet) ListenTCP(port uint16, ipv6Family bool) (net.Listener, error) {
	pn := ipv4.ProtocolNumber
	if ipv6Family {
		pn = ipv6.ProtocolNumber
	}
	return gonet.ListenTCP(v.stack, tcpip.FullAddress{NIC: 1, Port: port}, pn)
}

// --- DNS -------------------------------------------------------------------

func (v *VNet) dialDNS(ctx context.Context, network, _ string) (net.Conn, error) {
	var lastErr error = errors.New("no DNS server reachable in tunnel")
	for _, srv := range v.dns {
		if !v.usable(srv) {
			continue
		}
		c, err := v.DialAddr(ctx, network, netip.AddrPortFrom(srv, 53))
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// LookupHost resolves a name inside the tunnel and orders the result by the
// configured preference. IP literals are returned as-is.
func (v *VNet) LookupHost(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	now := time.Now()
	v.cacheMu.Lock()
	if e, ok := v.cache[host]; ok && now.Before(e.exp) {
		v.cacheMu.Unlock()
		return e.addrs, nil
	}
	v.cacheMu.Unlock()

	network := "ip"
	switch {
	case v.pref == OnlyIPv4 || !v.hasV6:
		network = "ip4"
	case v.pref == OnlyIPv6 || !v.hasV4:
		network = "ip6"
	}
	raw, err := v.resolver.LookupNetIP(ctx, network, host)
	if err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	for _, want6 := range []bool{v.pref == PreferIPv6 || v.pref == OnlyIPv6, !(v.pref == PreferIPv6 || v.pref == OnlyIPv6)} {
		for _, ip := range raw {
			ip = ip.Unmap()
			if ip.Is6() == want6 && v.usable(ip) {
				addrs = append(addrs, ip)
			}
		}
	}
	if len(addrs) == 0 {
		return nil, &net.DNSError{Err: "no usable address", Name: host, IsNotFound: true}
	}
	v.cacheMu.Lock()
	if len(v.cache) >= dnsCacheSize {
		for k, e := range v.cache {
			if now.After(e.exp) || len(v.cache) >= dnsCacheSize {
				delete(v.cache, k)
			}
		}
	}
	v.cache[host] = dnsEntry{addrs: addrs, exp: now.Add(dnsCacheTTL)}
	v.cacheMu.Unlock()
	return addrs, nil
}
