package netutil

import (
	"encoding/binary"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ipUnicastIf   = 31 // IP_UNICAST_IF
	ipv6UnicastIf = 31 // IPV6_UNICAST_IF
)

func bindToInterface(fd uintptr, v6 bool, iface *Iface) error {
	h := windows.Handle(fd)
	// IP_UNICAST_IF takes the index in network byte order.
	var be [4]byte
	binary.BigEndian.PutUint32(be[:], uint32(iface.Index))
	v4err := windows.SetsockoptInt(h, windows.IPPROTO_IP, ipUnicastIf, int(*(*uint32)(unsafe.Pointer(&be[0]))))
	if !v6 {
		return v4err
	}
	// Dual-stack sockets carry IPv4 too, so both are set; the IPv4 one may
	// be refused on a v6-only socket.
	return windows.SetsockoptInt(h, windows.IPPROTO_IPV6, ipv6UnicastIf, iface.Index)
}
