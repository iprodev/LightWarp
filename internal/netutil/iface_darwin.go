package netutil

import (
	"errors"
	"net"
	"syscall"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// DefaultInterface returns the interface of the primary (unscoped) IPv4
// default route, skipping the named interfaces.
func DefaultInterface(skip ...string) (*Iface, error) {
	for _, af := range []int{syscall.AF_INET, syscall.AF_INET6} {
		b, err := route.FetchRIB(af, route.RIBTypeRoute, 0)
		if err != nil {
			return nil, err
		}
		msgs, err := route.ParseRIB(route.RIBTypeRoute, b)
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			rm, ok := m.(*route.RouteMessage)
			if !ok || rm.Flags&unix.RTF_UP == 0 || rm.Flags&unix.RTF_GATEWAY == 0 || rm.Flags&unix.RTF_IFSCOPE != 0 {
				continue
			}
			if len(rm.Addrs) <= unix.RTAX_NETMASK || !isZero(rm.Addrs[unix.RTAX_DST]) || !isZero(rm.Addrs[unix.RTAX_NETMASK]) {
				continue
			}
			ifi, err := net.InterfaceByIndex(rm.Index)
			if err != nil || skipped(ifi.Name, skip) {
				continue
			}
			return &Iface{Name: ifi.Name, Index: ifi.Index}, nil
		}
	}
	return nil, errors.New("no default route")
}

func skipped(name string, skip []string) bool {
	for _, s := range skip {
		if s == name {
			return true
		}
	}
	return false
}

// isZero: an all-zero address; a missing netmask also means /0.
func isZero(a route.Addr) bool {
	switch a := a.(type) {
	case nil:
		return true
	case *route.Inet4Addr:
		return a.IP == [4]byte{}
	case *route.Inet6Addr:
		return a.IP == [16]byte{}
	}
	return false
}
