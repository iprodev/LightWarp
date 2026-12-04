package wg

import (
	"runtime"
	"testing"

	"github.com/iprodev/LightWarp/internal/netutil"
)

// LightBind asks for UDP buffers big enough for bursts of packets; with the
// kernel default (~208 KiB) a few TCP flows already overflow them.
func TestLightBindBuffers(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("buffer sizes are only checked on Linux")
	}
	rmax, wmax, ok := netutil.UDPBufferLimits()
	if !ok {
		t.Skip("net.core.rmem_max is not readable")
	}
	b := NewLightBind([3]byte{}, false, NoiseConfig{})
	if _, _, err := b.Open(0); err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	r, s := netutil.UDPBuffers(b.conn)
	if r < 2*min(netutil.UDPBuffer, rmax) || s < 2*min(netutil.UDPBuffer, wmax) {
		t.Fatalf("receive %d, send %d bytes; want at least %d/%d", r, s, 2*min(netutil.UDPBuffer, rmax), 2*min(netutil.UDPBuffer, wmax))
	}
}
