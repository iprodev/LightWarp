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

// Limits are shared by every front-end.
type Limits struct {
	// IdleTimeout closes a proxied connection after this long without
	// traffic in either direction, including half-closed ones (0 = never).
	IdleTimeout time.Duration
	// Conns caps concurrent client connections over all listeners sharing
	// it (nil = unlimited).
	Conns *ConnLimiter
}

// ConnLimiter is a non-blocking semaphore for client connections.
type ConnLimiter struct {
	sem      chan struct{}
	rejected atomic.Uint64
	lastWarn atomic.Int64
}

// NewConnLimiter returns nil (unlimited) for n <= 0.
func NewConnLimiter(n int) *ConnLimiter {
	if n <= 0 {
		return nil
	}
	return &ConnLimiter{sem: make(chan struct{}, n)}
}

func (l *ConnLimiter) acquire() bool {
	if l == nil {
		return true
	}
	select {
	case l.sem <- struct{}{}:
		return true
	default:
		l.rejected.Add(1)
		return false
	}
}

func (l *ConnLimiter) release() {
	if l != nil {
		<-l.sem
	}
}

// Active is the number of client connections being served.
func (l *ConnLimiter) Active() int {
	if l == nil {
		return 0
	}
	return len(l.sem)
}

// Rejected counts connections refused because the limit was reached.
func (l *ConnLimiter) Rejected() uint64 {
	if l == nil {
		return 0
	}
	return l.rejected.Load()
}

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

// serve runs an accept loop until the listener is closed.
func serve(ln net.Listener, log *slog.Logger, lim *ConnLimiter, handle func(net.Conn)) error {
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
		if !lim.acquire() {
			_ = c.Close()
			if now := time.Now().UnixNano(); now-lim.lastWarn.Load() > int64(10*time.Second) {
				lim.lastWarn.Store(now)
				log.Warn("connection limit reached, refusing new clients (proxy.max_conns)", "rejected_total", lim.Rejected())
			}
			continue
		}
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetKeepAlivePeriod(30 * time.Second)
			_ = tc.SetKeepAlive(true)
		}
		go func() {
			defer lim.release()
			handle(c)
		}()
	}
}
