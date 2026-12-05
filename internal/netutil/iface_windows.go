package netutil

import (
	"errors"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DefaultInterface returns the interface of the IPv4 default route with the
// lowest metric (IPv6 when there is none), skipping the named interfaces.
func DefaultInterface(skip ...string) (*Iface, error) {
	for _, af := range []uint16{windows.AF_INET, windows.AF_INET6} {
		var table *windows.MibIpForwardTable2
		if err := windows.GetIpForwardTable2(af, &table); err != nil {
			return nil, err
		}
		best, bestMetric := uint32(0), uint32(0)
		for _, r := range table.Rows() {
			if r.DestinationPrefix.PrefixLength != 0 || r.Loopback != 0 {
				continue
			}
			ifi, err := net.InterfaceByIndex(int(r.InterfaceIndex))
			if err != nil || skipped(ifi.Name, skip) || ifi.Flags&net.FlagUp == 0 {
				continue
			}
			if best == 0 || r.Metric < bestMetric {
				best, bestMetric = r.InterfaceIndex, r.Metric
			}
		}
		windows.FreeMibTable(unsafe.Pointer(table))
		if best != 0 {
			ifi, err := net.InterfaceByIndex(int(best))
			if err != nil {
				return nil, err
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
