package netutil

import (
	"net"
	"runtime"
	"testing"
)

// wantUDPBuffers is the smallest receive and send buffer SetUDPBuffers must
// reach: without CAP_NET_ADMIN Linux caps the request at rmem_max/wmem_max,
// and it stores twice the requested size.
func wantUDPBuffers(t testing.TB) (recv, send int) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("buffer sizes are only checked on Linux")
	}
	rmax, wmax, ok := UDPBufferLimits()
	if !ok {
		t.Skip("net.core.rmem_max is not readable")
	}
	return 2 * min(UDPBuffer, rmax), 2 * min(UDPBuffer, wmax)
}

func TestSetUDPBuffers(t *testing.T) {
	wantR, wantS := wantUDPBuffers(t)
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r0, s0 := UDPBuffers(c)
	SetUDPBuffers(c, UDPBuffer)
	r, s := UDPBuffers(c)
	if r < wantR || s < wantS || r < r0 || s < s0 {
		t.Fatalf("buffers %d/%d (were %d/%d), want at least %d/%d", r, s, r0, s0, wantR, wantS)
	}
	t.Logf("receive %d, send %d bytes", r, s)
}
