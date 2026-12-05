// Package tun lets a whole device use LightWarp like a VPN. It reads raw IP
// packets from a TUN device (on Android, the file descriptor of a
// VpnService), terminates every TCP and UDP flow in a userspace gVisor stack
// and relays each one through the pool, exactly as the SOCKS5 front-end
// would.
package tun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iprodev/LightWarp/internal/proxy"
	"github.com/iprodev/LightWarp/internal/safe"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/tcpip/transport/udp"
	"gvisor.dev/gvisor/pkg/waiter"
)

// Options configures a Stack.
type Options struct {
	// MTU of the TUN device (default 1500).
	MTU int
	// Pick chooses the tunnel for each new flow.
	Pick proxy.Picker
	// Idle returns how long a flow may stay silent before it is closed
	// (0 = never). UDP flows use at most udpIdle.
	Idle func() time.Duration
	// TCPBufferMax caps the per-connection TCP buffers (0 = 1 MiB).
	TCPBufferMax int
	Log          *slog.Logger
}

// Stats are the counters of a running Stack.
type Stats struct {
	Since   time.Time `json:"since"`
	Flows   int64     `json:"flows"`    // open TCP and UDP flows
	RxBytes uint64    `json:"rx_bytes"` // from the device to the internet
	TxBytes uint64    `json:"tx_bytes"` // from the internet to the device
}

// Stack serves one TUN device until it is closed or the device fails.
type Stack struct {
	dev    io.ReadWriteCloser
	ep     *channel.Endpoint
	s      *stack.Stack
	o      Options
	mtu    int
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
	done   chan struct{}
	err    error
	since  time.Time
	flows  atomic.Int64
	rx, tx atomic.Uint64
}

const (
	// UDP flows are cheap to recreate; DNS ones are one-shot.
	udpIdle = 2 * time.Minute
	dnsIdle = 15 * time.Second
	// SYNs waiting for a tunnel dial at once.
	maxInFlight = 1024
	dialTimeout = 20 * time.Second
	nic         = 1
)

// Start serves dev. The Stack owns dev and closes it when it stops.
func Start(dev io.ReadWriteCloser, o Options) (*Stack, error) {
	if o.Pick == nil {
		return nil, errors.New("tun: no picker")
	}
	if o.MTU <= 0 {
		o.MTU = 1500
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Idle == nil {
		o.Idle = func() time.Duration { return 10 * time.Minute }
	}
	if o.TCPBufferMax < tcp.MinBufferSize {
		o.TCPBufferMax = 1 << 20
	}
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol, ipv6.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol, udp.NewProtocol},
	})
	def := min(128<<10, o.TCPBufferMax)
	sack := tcpip.TCPSACKEnabled(true)
	moderate := tcpip.TCPModerateReceiveBufferOption(true)
	rcv := tcpip.TCPReceiveBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: def, Max: o.TCPBufferMax}
	snd := tcpip.TCPSendBufferSizeRangeOption{Min: tcp.MinBufferSize, Default: def, Max: o.TCPBufferMax}
	for _, opt := range []tcpip.SettableTransportProtocolOption{&sack, &moderate, &rcv, &snd} {
		if err := s.SetTransportProtocolOption(tcp.ProtocolNumber, opt); err != nil {
			s.Close()
			return nil, fmt.Errorf("tun: gvisor option %T: %v", opt, err)
		}
	}
	t := &Stack{
		dev:   dev,
		ep:    channel.New(512, uint32(o.MTU), ""),
		s:     s,
		o:     o,
		mtu:   o.MTU,
		done:  make(chan struct{}),
		since: time.Now(),
	}
	t.ctx, t.cancel = context.WithCancel(context.Background())
	if err := s.CreateNIC(nic, t.ep); err != nil {
		s.Close()
		return nil, fmt.Errorf("tun: CreateNIC: %v", err)
	}
	// Accept packets for every address and answer from it.
	s.SetPromiscuousMode(nic, true)
	s.SetSpoofing(nic, true)
	s.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: nic},
		{Destination: header.IPv6EmptySubnet, NIC: nic},
	})
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcp.NewForwarder(s, 0, maxInFlight, t.handleTCP).HandlePacket)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, udp.NewForwarder(s, t.handleUDP).HandlePacket)

	t.wg.Add(2)
	go t.readDevice()
	go t.writeDevice()
	return t, nil
}

// Done is closed once the Stack has stopped.
func (t *Stack) Done() <-chan struct{} { return t.done }

// Err returns why the Stack stopped (nil if it was closed).
func (t *Stack) Err() error {
	select {
	case <-t.done:
		return t.err
	default:
		return nil
	}
}

// Stats returns the current counters.
func (t *Stack) Stats() Stats {
	return Stats{Since: t.since, Flows: t.flows.Load(), RxBytes: t.rx.Load(), TxBytes: t.tx.Load()}
}

// Close stops the stack, all its flows and the device.
func (t *Stack) Close() error {
	t.stop(nil)
	<-t.done
	return nil
}

func (t *Stack) stop(err error) {
	t.once.Do(func() {
		t.err = err
		t.cancel()
		_ = t.dev.Close() // unblocks readDevice
		t.ep.Close()      // unblocks writeDevice
		go func() {
			t.wg.Wait()
			t.s.Close() // closes every endpoint, which ends the relays
			t.s.Wait()
			close(t.done)
		}()
	})
}

// readDevice feeds packets from the device into the stack.
func (t *Stack) readDevice() {
	defer t.wg.Done()
	defer safe.Recover(t.o.Log, "tun read")
	buf := make([]byte, t.mtu+64)
	for {
		n, err := t.dev.Read(buf)
		if err != nil {
			if t.ctx.Err() == nil {
				t.o.Log.Warn("TUN device read failed", "err", err)
				go t.stop(fmt.Errorf("read: %w", err))
			}
			return
		}
		if n == 0 {
			continue
		}
		var proto tcpip.NetworkProtocolNumber
		switch buf[0] >> 4 {
		case 4:
			proto = header.IPv4ProtocolNumber
		case 6:
			proto = header.IPv6ProtocolNumber
		default:
			continue
		}
		pb := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(buf[:n])})
		t.ep.InjectInbound(proto, pb)
		pb.DecRef()
	}
}

// writeDevice writes the stack's packets to the device.
func (t *Stack) writeDevice() {
	defer t.wg.Done()
	defer safe.Recover(t.o.Log, "tun write")
	for {
		pkt := t.ep.ReadContext(t.ctx)
		if pkt == nil {
			return
		}
		view := pkt.ToView()
		pkt.DecRef()
		_, err := t.dev.Write(view.AsSlice())
		view.Release()
		if err != nil && t.ctx.Err() == nil {
			if errors.Is(err, os.ErrClosed) {
				go t.stop(fmt.Errorf("write: %w", err))
				return
			}
			// A full device queue drops the packet; TCP resends it.
			t.o.Log.Debug("TUN device write failed", "err", err)
		}
	}
}

func addrPort(a tcpip.Address, port uint16) netip.AddrPort {
	ip, _ := netip.AddrFromSlice(a.AsSlice())
	return netip.AddrPortFrom(ip.Unmap(), port)
}

// handleTCP runs in its own goroutine per SYN. It dials the target first, so
// an unreachable target is refused instead of accepted and then dropped.
func (t *Stack) handleTCP(r *tcp.ForwarderRequest) {
	defer safe.Recover(t.o.Log, "tun tcp")
	id := r.ID()
	src := addrPort(id.RemoteAddress, id.RemotePort)
	dst := addrPort(id.LocalAddress, id.LocalPort)
	d, done, err := t.o.Pick(net.TCPAddrFromAddrPort(src))
	if err != nil {
		r.Complete(true)
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(t.ctx, dialTimeout)
	up, err := d.DialContext(ctx, "tcp", dst.String())
	cancel()
	if err != nil {
		t.o.Log.Debug("tun: dial failed", "target", dst, "err", err)
		r.Complete(true)
		return
	}
	var wq waiter.Queue
	ep, terr := r.CreateEndpoint(&wq)
	if terr != nil {
		_ = up.Close()
		r.Complete(true)
		return
	}
	r.Complete(false)
	ep.SocketOptions().SetKeepAlive(true)
	c := gonet.NewTCPConn(&wq, ep)
	t.flows.Add(1)
	defer t.flows.Add(-1)
	proxy.Relay(&counted{Conn: c, rx: &t.rx, tx: &t.tx}, up, t.o.Idle())
}

// handleUDP runs in the stack's packet path: it only registers the flow and
// leaves the rest to a goroutine.
func (t *Stack) handleUDP(r *udp.ForwarderRequest) {
	id := r.ID()
	src := addrPort(id.RemoteAddress, id.RemotePort)
	dst := addrPort(id.LocalAddress, id.LocalPort)
	var wq waiter.Queue
	ep, terr := r.CreateEndpoint(&wq)
	if terr != nil {
		return
	}
	c := gonet.NewUDPConn(&wq, ep)
	t.flows.Add(1)
	go func() {
		defer t.flows.Add(-1)
		defer c.Close()
		defer safe.Recover(t.o.Log, "tun udp")
		t.relayUDP(c, src, dst)
	}()
}

// relayUDP forwards one UDP flow (one source and one destination) through a
// tunnel until it has been idle for a while.
func (t *Stack) relayUDP(c *gonet.UDPConn, src, dst netip.AddrPort) {
	d, done, err := t.o.Pick(net.UDPAddrFromAddrPort(src))
	if err != nil {
		return
	}
	defer done()
	pc, err := d.ListenPacket(dst.Addr().Is6())
	if err != nil {
		t.o.Log.Debug("tun: udp socket failed", "target", dst, "err", err)
		return
	}
	defer pc.Close()
	idle := udpIdle
	if dst.Port() == 53 {
		idle = dnsIdle
	}
	if i := t.o.Idle(); i > 0 && i < idle {
		idle = i
	}
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	to := net.UDPAddrFromAddrPort(dst)

	go func() {
		defer safe.Recover(t.o.Log, "tun udp in")
		defer c.Close()
		buf := make([]byte, 64<<10)
		for {
			_ = pc.SetReadDeadline(time.Now().Add(idle))
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				if isTimeout(err) && time.Since(time.Unix(0, last.Load())) < idle {
					continue
				}
				return
			}
			// The flow is connected to dst; answers from elsewhere have no
			// way back to the app.
			if ua, ok := from.(*net.UDPAddr); !ok || ua.AddrPort().Addr().Unmap() != dst.Addr() || ua.AddrPort().Port() != dst.Port() {
				continue
			}
			last.Store(time.Now().UnixNano())
			if _, err := c.Write(buf[:n]); err != nil {
				return
			}
			t.tx.Add(uint64(n))
		}
	}()

	buf := make([]byte, 64<<10)
	for {
		_ = c.SetReadDeadline(time.Now().Add(idle))
		n, err := c.Read(buf)
		if err != nil {
			if isTimeout(err) && time.Since(time.Unix(0, last.Load())) < idle {
				continue
			}
			return
		}
		last.Store(time.Now().UnixNano())
		if _, err := pc.WriteTo(buf[:n], to); err != nil {
			t.o.Log.Debug("tun: udp send failed", "target", dst, "err", err)
			return
		}
		t.rx.Add(uint64(n))
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// counted counts the bytes of the device side of a TCP flow.
type counted struct {
	net.Conn
	rx, tx *atomic.Uint64
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.rx.Add(uint64(n))
	return n, err
}

func (c *counted) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.tx.Add(uint64(n))
	return n, err
}

// CloseWrite keeps half-close working through the wrapper.
func (c *counted) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return c.Conn.Close()
}
