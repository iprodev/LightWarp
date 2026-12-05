package netutil

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"sync/atomic"
	"syscall"
)

// The desktop VPN routes the whole system into a TUN device. The engine's
// own sockets (to the WARP endpoints, the WARP API and DNS) must not follow
// that route, or the tunnels would carry themselves; they are pinned to the
// real network interface instead.

// Iface is a network interface sockets can be pinned to.
type Iface struct {
	Name  string
	Index int
}

var outbound atomic.Pointer[Iface]

// SetOutbound pins every socket the engine opens from now on to iface (nil
// lifts the pin). The system resolver is switched to Go's own, whose
// sockets are pinned too.
func SetOutbound(iface *Iface) {
	outbound.Store(iface)
	if iface != nil {
		net.DefaultResolver.PreferGo = true
		net.DefaultResolver.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			return Dialer().DialContext(ctx, network, address)
		}
	}
}

// Outbound returns the pinned interface, or nil.
func Outbound() *Iface { return outbound.Load() }

// Control pins a socket to the outbound interface, if one is set. It fits
// net.Dialer.Control and net.ListenConfig.Control.
func Control(network, address string, c syscall.RawConn) error {
	iface := outbound.Load()
	if iface == nil {
		return nil
	}
	// Loopback (a local DNS stub, the engine's own ports) stays local.
	if host, _, err := net.SplitHostPort(address); err == nil {
		if ip, err := netip.ParseAddr(host); err == nil && ip.Unmap().IsLoopback() {
			return nil
		}
	}
	v6 := network != "" && network[len(network)-1] == '6'
	var err error
	if cerr := c.Control(func(fd uintptr) { err = bindToInterface(fd, v6, iface) }); cerr != nil {
		return cerr
	}
	if err != nil {
		return &net.OpError{Op: "bind to " + iface.Name + " (#" + strconv.Itoa(iface.Index) + ")", Net: network, Err: err}
	}
	return nil
}

// Dialer returns a dialer whose sockets follow the outbound pin.
func Dialer() *net.Dialer { return &net.Dialer{Control: Control} }

// ListenUDP is net.ListenUDP with the outbound pin.
func ListenUDP(network string, laddr *net.UDPAddr) (*net.UDPConn, error) {
	addr := ""
	if laddr != nil {
		addr = laddr.String()
	}
	lc := net.ListenConfig{Control: Control}
	pc, err := lc.ListenPacket(context.Background(), network, addr)
	if err != nil {
		return nil, err
	}
	return pc.(*net.UDPConn), nil
}
