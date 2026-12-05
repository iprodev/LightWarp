// Package proxy implements the SOCKS5 and HTTP front-ends. They are
// transport-agnostic: every connection asks a Picker for the Dialer (one
// WARP tunnel) it should leave through.
package proxy

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iprodev/LightWarp/internal/safe"
)

// Dialer is one egress path (a WARP tunnel).
type Dialer interface {
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
	LookupHost(ctx context.Context, host string) ([]netip.Addr, error)
	ListenPacket(ipv6 bool) (net.PacketConn, error)
}

// Picker chooses the egress for a new client connection. done must be called
// when the client connection ends (used for least-connection balancing and
// stats).
type Picker func(client net.Addr) (d Dialer, done func(), err error)

// Auth holds optional username/password credentials.
type Auth struct {
	Username string
	Password string
}

// Enabled reports whether credentials are required.
func (a Auth) Enabled() bool { return a.Username != "" || a.Password != "" }

// Check compares in constant time.
func (a Auth) Check(user, pass string) bool {
	u := subtle.ConstantTimeCompare([]byte(user), []byte(a.Username))
	p := subtle.ConstantTimeCompare([]byte(pass), []byte(a.Password))
	return u&p == 1
}

// ErrNoEgress is returned by pickers when no tunnel is available.
var ErrNoEgress = errors.New("no WARP tunnel available")

const dialTimeout = 20 * time.Second

// bufPool holds relay buffers. 16 KiB keeps per-connection memory low while
// still filling a WireGuard MTU many times per syscall.
var bufPool = sync.Pool{New: func() any { b := make([]byte, 16<<10); return &b }}

type closeWriter interface{ CloseWrite() error }

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// relay copies both directions until both are done, then closes both ends.
// With idle > 0 the pair is torn down once neither direction has moved data
// for that long, which also reaps half-closed connections whose peer never
// finishes.
func relay(a, b net.Conn, idle time.Duration) {
	var last atomic.Int64
	last.Store(time.Now().UnixNano())
	var wg sync.WaitGroup
	wg.Add(2)
	cp := func(dst, src net.Conn) {
		defer wg.Done()
		defer safe.Recover(nil, "relay")
		bp := bufPool.Get().(*[]byte)
		defer bufPool.Put(bp)
		buf := *bp
		var err error
		for {
			if idle > 0 {
				_ = src.SetReadDeadline(time.Now().Add(idle))
			}
			n, rerr := src.Read(buf)
			if n > 0 {
				last.Store(time.Now().UnixNano())
				if idle > 0 {
					_ = dst.SetWriteDeadline(time.Now().Add(idle))
				}
				if _, werr := dst.Write(buf[:n]); werr != nil {
					err = werr
					break
				}
			}
			if rerr != nil {
				if idle > 0 && isTimeout(rerr) && time.Since(time.Unix(0, last.Load())) < idle {
					continue // the other direction is still busy
				}
				if rerr != io.EOF {
					err = rerr
				}
				break
			}
		}
		if err != nil {
			// Reset, broken pipe or idle: tear down both directions now.
			_ = a.Close()
			_ = b.Close()
			return
		}
		if cw, ok := dst.(closeWriter); ok {
			_ = cw.CloseWrite()
		} else {
			_ = dst.Close()
		}
	}
	go cp(a, b)
	go cp(b, a)
	wg.Wait()
	_ = a.Close()
	_ = b.Close()
}

// serve runs an accept loop until the listener is closed. Every client is
// admitted by the Guard and served in its own goroutine; a panic there drops
// that client only.
func serve(ln net.Listener, log *slog.Logger, g *Guard, handle func(net.Conn, *Settings)) error {
	var delay time.Duration
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			// EMFILE, ENFILE and friends: back off instead of spinning.
			if delay == 0 {
				delay = 5 * time.Millisecond
			} else if delay *= 2; delay > time.Second {
				delay = time.Second
			}
			log.Warn("accept error, retrying", "err", err, "delay", delay)
			time.Sleep(delay)
			continue
		}
		delay = 0
		t, why := g.admit(c.RemoteAddr())
		if why != admitted {
			_ = c.Close()
			if why != refusedBanned {
				if now := time.Now().UnixNano(); now-g.lastWarn.Load() > int64(10*time.Second) {
					g.lastWarn.Store(now)
					if why == refusedTotal {
						log.Warn("connection limit reached, refusing new clients (proxy.max_conns)", "rejected_total", g.Rejected())
					} else {
						log.Warn("too many connections from one client, refusing (proxy.max_conns_per_ip)", "client", t.key, "rejected_total", g.Rejected())
					}
				}
			}
			continue
		}
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetKeepAlivePeriod(30 * time.Second)
			_ = tc.SetKeepAlive(true)
		}
		set := g.settings()
		go func() {
			defer g.release(t)
			defer c.Close()
			defer safe.Recover(log, "proxy client "+c.RemoteAddr().String())
			handle(c, set)
		}()
	}
}

// Relay copies a and b into each other until both directions are done or
// idle (0 = never), then closes both. Other front-ends (the TUN device) use
// it to behave like the proxies.
func Relay(a, b net.Conn, idle time.Duration) { relay(a, b, idle) }
