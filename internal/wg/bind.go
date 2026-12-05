// Package wg runs WARP WireGuard tunnels fully in userspace with a small
// memory footprint: one UDP socket and a tuned gVisor stack per tunnel, no
// TUN device, no root.
package wg

import (
	"crypto/rand"
	"errors"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/iprodev/LightWarp/internal/netutil"
	"github.com/iprodev/LightWarp/third_party/wireguard-go/conn"
)

// NoiseConfig sends junk UDP datagrams right before every handshake
// initiation. Some DPI systems lose track of the flow when the first packets
// do not look like WireGuard. Count 0 disables it.
type NoiseConfig struct {
	Count   int
	MinSize int
	MaxSize int
	Delay   time.Duration
}

// LightBind is a conn.Bind with a batch size of one and a single
// dual-stack socket. wireguard-go's default bind pre-allocates
// 128 x 64 KiB receive buffers per socket (and opens two sockets), which is
// what makes one-process-per-proxy setups cost ~10 MB each. With a batch of
// one, a tunnel holds a single receive buffer.
//
// It also writes Cloudflare's 3 "reserved" bytes (client_id) into every
// outgoing message and clears them on the way in, so wireguard-go sees
// standard WireGuard.
type LightBind struct {
	mu       sync.Mutex
	conn     *net.UDPConn
	reserved [3]byte
	useRes   bool
	noise    NoiseConfig
}

// NewLightBind creates a bind. reserved is ignored when useReserved is false.
func NewLightBind(reserved [3]byte, useReserved bool, noise NoiseConfig) *LightBind {
	if noise.MaxSize < noise.MinSize {
		noise.MaxSize = noise.MinSize
	}
	return &LightBind{reserved: reserved, useRes: useReserved, noise: noise}
}

type endpoint struct{ dst netip.AddrPort }

func (e *endpoint) ClearSrc()           {}
func (e *endpoint) SrcToString() string { return "" }
func (e *endpoint) DstToString() string { return e.dst.String() }
func (e *endpoint) DstToBytes() []byte  { b, _ := e.dst.MarshalBinary(); return b }
func (e *endpoint) DstIP() netip.Addr   { return e.dst.Addr() }
func (e *endpoint) SrcIP() netip.Addr   { return netip.Addr{} }

// Open implements conn.Bind.
func (b *LightBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	c, err := netutil.ListenUDP("udp", &net.UDPAddr{Port: int(port)})
	if err != nil {
		c, err = netutil.ListenUDP("udp4", &net.UDPAddr{Port: int(port)})
		if err != nil {
			return nil, 0, err
		}
	}
	// Bursts from a few TCP flows overflow the kernel's ~208 KiB default, and
	// every drop slows TCP inside the tunnel down.
	netutil.SetUDPBuffers(c, netutil.UDPBuffer)
	b.conn = c
	actual := uint16(c.LocalAddr().(*net.UDPAddr).Port)
	return []conn.ReceiveFunc{b.makeReceive(c)}, actual, nil
}

func (b *LightBind) makeReceive(c *net.UDPConn) conn.ReceiveFunc {
	return func(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		n, addr, err := c.ReadFromUDPAddrPort(packets[0])
		if err != nil {
			return 0, err
		}
		if n >= 4 {
			// Standard WireGuard always has these zero; Cloudflare may not.
			packets[0][1], packets[0][2], packets[0][3] = 0, 0, 0
		}
		sizes[0] = n
		eps[0] = &endpoint{dst: netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())}
		return 1, nil
	}
}

// Close implements conn.Bind.
func (b *LightBind) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn == nil {
		return nil
	}
	err := b.conn.Close()
	b.conn = nil
	return err
}

// SetMark implements conn.Bind (fwmark is irrelevant without kernel routing).
func (b *LightBind) SetMark(uint32) error { return nil }

// BatchSize implements conn.Bind.
func (b *LightBind) BatchSize() int { return 1 }

// ParseEndpoint implements conn.Bind.
func (b *LightBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return nil, err
	}
	return &endpoint{dst: netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())}, nil
}

// Send implements conn.Bind.
func (b *LightBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	b.mu.Lock()
	c := b.conn
	b.mu.Unlock()
	if c == nil {
		return net.ErrClosed
	}
	e, ok := ep.(*endpoint)
	if !ok {
		return errors.New("wg: foreign endpoint type")
	}
	for _, buf := range bufs {
		if len(buf) >= 4 {
			if b.noise.Count > 0 && buf[0] == 1 && len(buf) == 148 {
				b.sendNoise(c, e.dst)
			}
			if b.useRes {
				buf[1], buf[2], buf[3] = b.reserved[0], b.reserved[1], b.reserved[2]
			}
		}
		if _, err := c.WriteToUDPAddrPort(buf, e.dst); err != nil {
			return err
		}
	}
	return nil
}

func (b *LightBind) sendNoise(c *net.UDPConn, dst netip.AddrPort) {
	SendNoise(c, dst, b.noise)
}

// SendNoise writes cfg.Count random datagrams to dst.
func SendNoise(c *net.UDPConn, dst netip.AddrPort, cfg NoiseConfig) {
	for i := 0; i < cfg.Count; i++ {
		size := cfg.MinSize
		if span := cfg.MaxSize - cfg.MinSize; span > 0 {
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(span+1)))
			size += int(n.Int64())
		}
		if size <= 0 {
			size = 1
		}
		junk := make([]byte, size)
		_, _ = rand.Read(junk)
		// Never look like a real WireGuard message type (1..4).
		if junk[0] >= 1 && junk[0] <= 4 {
			junk[0] += 4
		}
		_, _ = c.WriteToUDPAddrPort(junk, dst)
		if cfg.Delay > 0 {
			time.Sleep(cfg.Delay)
		}
	}
}
