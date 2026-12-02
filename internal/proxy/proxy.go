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

// relay copies both directions until both are done, then closes both ends.
func relay(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	cp := func(dst, src net.Conn) {
		defer wg.Done()
		bp := bufPool.Get().(*[]byte)
		// Hide ReadFrom/WriteTo so io.CopyBuffer really uses our pooled
		// buffer instead of allocating its own 32 KiB one.
		_, err := io.CopyBuffer(struct{ io.Writer }{dst}, struct{ io.Reader }{src}, *bp)
		bufPool.Put(bp)
		if err != nil {
			// Reset or broken pipe: tear down both directions now.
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
func serve(ln net.Listener, log *slog.Logger, handle func(net.Conn)) error {
	var delay time.Duration
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				if delay == 0 {
					delay = 5 * time.Millisecond
				} else if delay *= 2; delay > time.Second {
					delay = time.Second
				}
				log.Warn("accept error, retrying", "err", err, "delay", delay)
				time.Sleep(delay)
				continue
			}
			// EMFILE and friends: back off instead of spinning.
			log.Warn("accept error", "err", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		delay = 0
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.SetKeepAlivePeriod(30 * time.Second)
			_ = tc.SetKeepAlive(true)
		}
		go handle(c)
	}
}
