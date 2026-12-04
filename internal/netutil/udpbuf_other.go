//go:build !linux

package netutil

import "net"

func forceUDPBuffers(*net.UDPConn, int) {}

func udpBuffers(*net.UDPConn) (recv, send int) { return 0, 0 }

func udpBufferLimits() (recv, send int, ok bool) { return 0, 0, false }
