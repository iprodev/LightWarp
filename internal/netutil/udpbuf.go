package netutil

import "net"

// UDPBuffer is the send and receive buffer size LightWarp asks for on its UDP
// sockets. The kernel default (about 208 KiB) holds only around 100 packets:
// a burst from a few TCP flows overflows it, and every dropped packet makes
// TCP slow down. The buffers are kernel memory that is used only while packets
// wait, so a bigger limit does not raise the process's RSS.
//
// Without root (CAP_NET_ADMIN) Linux caps the size at net.core.rmem_max and
// net.core.wmem_max; UDPBufferLimit is the value to raise those to.
const UDPBuffer = 2 << 20

// UDPBufferLimit is the net.core.rmem_max/wmem_max that gives LightWarp's own
// sockets and the QUIC (MASQUE) sockets their full buffers.
const UDPBufferLimit = 4 << 20

// SetUDPBuffers raises c's send and receive buffers to n bytes, as far as the
// system allows. Errors are ignored: a smaller buffer still works.
func SetUDPBuffers(c *net.UDPConn, n int) {
	_ = c.SetReadBuffer(n)
	_ = c.SetWriteBuffer(n)
	forceUDPBuffers(c, n)
}

// UDPBuffers reports c's current receive and send buffer sizes as the kernel
// accounts them (Linux doubles the requested size), or zeros when unknown.
func UDPBuffers(c *net.UDPConn) (recv, send int) {
	return udpBuffers(c)
}

// UDPBufferLimits reports net.core.rmem_max and net.core.wmem_max; ok is
// false where they cannot be read (other systems, a restricted /proc).
func UDPBufferLimits() (recv, send int, ok bool) {
	return udpBufferLimits()
}
