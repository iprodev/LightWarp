package masque

import "encoding/binary"

// packetTooBig builds the ICMP answer a router would send for pkt when the
// path only carries mtu bytes: "fragmentation needed" for IPv4, "packet too
// big" for IPv6. Fed back into the tunnel's TCP/IP stack it makes TCP send
// smaller segments right away, instead of losing every full-size segment
// until QUIC's path MTU discovery has grown the datagram size.
func packetTooBig(pkt []byte, mtu int) []byte {
	if len(pkt) == 0 || mtu <= 0 {
		return nil
	}
	switch pkt[0] >> 4 {
	case 4:
		return tooBig4(pkt, mtu)
	case 6:
		return tooBig6(pkt, mtu)
	}
	return nil
}

func tooBig4(pkt []byte, mtu int) []byte {
	ihl := int(pkt[0]&0x0f) * 4
	if len(pkt) < 20 || ihl < 20 || len(pkt) < ihl+8 {
		return nil
	}
	if pkt[9] == 1 {
		switch pkt[ihl] {
		case 3, 4, 5, 11, 12:
			return nil // never answer an ICMP error with another one
		}
	}
	if mtu < 68 {
		mtu = 68
	}
	// RFC 1812: quote as much of the packet as fits in 576 bytes.
	quote := pkt
	if max := 576 - 20 - 8; len(quote) > max {
		quote = quote[:max]
	}
	out := make([]byte, 20+8+len(quote))
	out[0] = 0x45
	binary.BigEndian.PutUint16(out[2:4], uint16(len(out)))
	out[8] = 64 // TTL
	out[9] = 1  // ICMP
	copy(out[12:16], pkt[16:20])
	copy(out[16:20], pkt[12:16])
	binary.BigEndian.PutUint16(out[10:12], checksum(out[:20], 0))
	icmp := out[20:]
	icmp[0], icmp[1] = 3, 4 // destination unreachable, fragmentation needed
	binary.BigEndian.PutUint16(icmp[6:8], uint16(mtu))
	copy(icmp[8:], quote)
	binary.BigEndian.PutUint16(icmp[2:4], checksum(icmp, 0))
	return out
}

func tooBig6(pkt []byte, mtu int) []byte {
	if len(pkt) < 40 || pkt[6] == 58 && len(pkt) > 40 && pkt[40] < 128 {
		return nil // too short, or itself an ICMPv6 error
	}
	if mtu < 1280 {
		mtu = 1280 // the IPv6 minimum; a stack ignores anything lower
	}
	quote := pkt
	if max := 1280 - 40 - 8; len(quote) > max {
		quote = quote[:max]
	}
	plen := 8 + len(quote)
	out := make([]byte, 40+plen)
	out[0] = 0x60
	binary.BigEndian.PutUint16(out[4:6], uint16(plen))
	out[6] = 58 // ICMPv6
	out[7] = 64 // hop limit
	copy(out[8:24], pkt[24:40])
	copy(out[24:40], pkt[8:24])
	icmp := out[40:]
	icmp[0] = 2 // packet too big
	binary.BigEndian.PutUint32(icmp[4:8], uint32(mtu))
	copy(icmp[8:], quote)
	// Pseudo-header: source, destination, length, next header.
	var sum uint32
	for i := 8; i < 40; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(out[i : i+2]))
	}
	sum += uint32(plen) + 58
	binary.BigEndian.PutUint16(icmp[2:4], checksum(icmp, sum))
	return out
}

// checksum is the Internet checksum of b, starting from a partial sum.
func checksum(b []byte, sum uint32) uint16 {
	for len(b) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) == 1 {
		sum += uint32(b[0]) << 8
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	return ^uint16(sum)
}
