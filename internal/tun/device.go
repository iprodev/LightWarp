package tun

import (
	"io"
	"sync"

	wgtun "github.com/iprodev/LightWarp/third_party/wireguard-go/tun"
)

// headroom in front of every packet for the device's own header (4 bytes on
// macOS, the 10-byte virtio header on Linux).
const headroom = 16

// FromDevice turns a wireguard-go TUN device (batched reads and writes with
// headroom) into one packet per Read and Write, as Start expects.
func FromDevice(d wgtun.Device, mtu int) io.ReadWriteCloser {
	n := max(d.BatchSize(), 1)
	w := &wgDevice{d: d, bufs: make([][]byte, n), sizes: make([]int, n), wbuf: make([]byte, headroom+mtu+64)}
	for i := range w.bufs {
		w.bufs[i] = make([]byte, headroom+mtu+64)
	}
	return w
}

type wgDevice struct {
	d wgtun.Device

	rmu         sync.Mutex
	bufs        [][]byte
	sizes       []int
	count, next int

	wmu  sync.Mutex
	wbuf []byte
}

func (w *wgDevice) Read(p []byte) (int, error) {
	w.rmu.Lock()
	defer w.rmu.Unlock()
	for w.next >= w.count {
		n, err := w.d.Read(w.bufs, w.sizes, headroom)
		w.count, w.next = n, 0
		if n == 0 && err != nil {
			return 0, err
		}
	}
	i := w.next
	w.next++
	return copy(p, w.bufs[i][headroom:headroom+w.sizes[i]]), nil
}

func (w *wgDevice) Write(p []byte) (int, error) {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	if headroom+len(p) > len(w.wbuf) {
		w.wbuf = make([]byte, headroom+len(p))
	}
	buf := w.wbuf[:headroom+len(p)]
	copy(buf[headroom:], p)
	if _, err := w.d.Write([][]byte{buf}, headroom); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *wgDevice) Close() error { return w.d.Close() }
