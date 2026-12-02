package proxy

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// HTTP is an HTTP/1.1 forward proxy (CONNECT tunnelling and plain requests).
type HTTP struct {
	Pick   Picker
	Auth   Auth
	Log    *slog.Logger
	Limits Limits
}

// Serve accepts connections until ln is closed.
func (h *HTTP) Serve(ln net.Listener) error {
	return serve(ln, h.Log, h.Limits.Conns, h.handle)
}

var hopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

func (h *HTTP) authorized(r *http.Request) bool {
	if !h.Auth.Enabled() {
		return true
	}
	v := r.Header.Get("Proxy-Authorization")
	scheme, cred, ok := strings.Cut(v, " ")
	if !ok || !strings.EqualFold(scheme, "Basic") {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cred))
	if err != nil {
		return false
	}
	user, pass, _ := strings.Cut(string(raw), ":")
	return h.Auth.Check(user, pass)
}

func simpleResponse(c net.Conn, code int, extra string) {
	body := http.StatusText(code) + "\n"
	_, _ = io.WriteString(c, "HTTP/1.1 "+itoa(code)+" "+http.StatusText(code)+"\r\n"+extra+
		"Content-Type: text/plain\r\nContent-Length: "+itoa(len(body))+"\r\nConnection: close\r\n\r\n"+body)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (h *HTTP) handle(c net.Conn) {
	defer c.Close()
	br := bufio.NewReaderSize(c, 4096)
	_ = c.SetReadDeadline(time.Now().Add(60 * time.Second))
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if !h.authorized(req) {
		simpleResponse(c, http.StatusProxyAuthRequired, "Proxy-Authenticate: Basic realm=\"LightWarp\"\r\n")
		return
	}
	d, done, err := h.Pick(c.RemoteAddr())
	if err != nil {
		simpleResponse(c, http.StatusServiceUnavailable, "")
		return
	}
	defer done()

	if req.Method == http.MethodConnect {
		h.connect(c, br, req, d)
		return
	}
	h.forward(c, br, req, d)
}

func (h *HTTP) connect(c net.Conn, br *bufio.Reader, req *http.Request, d Dialer) {
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	up, err := d.DialContext(ctx, "tcp", req.Host)
	cancel()
	if err != nil {
		h.Log.Debug("http connect failed", "target", req.Host, "err", err)
		simpleResponse(c, http.StatusBadGateway, "")
		return
	}
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		up.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	client := c
	if br.Buffered() > 0 {
		client = &bufferedConn{Conn: c, r: br}
	}
	relay(client, up, h.Limits.IdleTimeout)
}

func (h *HTTP) forward(c net.Conn, br *bufio.Reader, req *http.Request, d Dialer) {
	var (
		up     net.Conn
		upHost string
		upr    *bufio.Reader
	)
	defer func() {
		if up != nil {
			up.Close()
		}
	}()
	for {
		if req.URL.Scheme != "http" || req.URL.Host == "" {
			simpleResponse(c, http.StatusBadRequest, "")
			return
		}
		host := req.URL.Host
		if _, _, err := net.SplitHostPort(host); err != nil {
			host = net.JoinHostPort(strings.Trim(host, "[]"), "80")
		}
		if up == nil || host != upHost {
			if up != nil {
				up.Close()
			}
			ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
			var err error
			up, err = d.DialContext(ctx, "tcp", host)
			cancel()
			if err != nil {
				up = nil
				simpleResponse(c, http.StatusBadGateway, "")
				return
			}
			if idle := h.Limits.IdleTimeout; idle > 0 {
				up = &idleConn{Conn: up, idle: idle} // a stuck upstream must not pin us
			}
			upHost, upr = host, bufio.NewReaderSize(up, 4096)
		}
		keepAlive := !req.Close && req.ProtoAtLeast(1, 1)
		client11 := req.ProtoAtLeast(1, 1)
		for _, hh := range hopHeaders {
			req.Header.Del(hh)
		}
		req.RequestURI = ""
		_ = c.SetReadDeadline(time.Time{})

		// Send the request (its body streams from the client) while reading
		// the answer. With "Expect: 100-continue" the client only sends the
		// body after the upstream's interim "100 Continue", so writing first
		// and reading afterwards would deadlock.
		wdone := make(chan error, 1)
		go func(r *http.Request, w net.Conn) { wdone <- r.Write(w) }(req, up)

		var resp *http.Response
		var err error
		for {
			resp, err = http.ReadResponse(upr, req)
			if err != nil || resp.StatusCode >= 200 || resp.StatusCode == http.StatusSwitchingProtocols {
				break
			}
			if client11 { // HTTP/1.0 clients do not understand 1xx
				if err = writeInterim(c, resp); err != nil {
					break
				}
			}
		}
		if err != nil {
			up.Close() // also unblocks the request writer
			up = nil
			simpleResponse(c, http.StatusBadGateway, "")
			return
		}
		for _, hh := range hopHeaders {
			if hh != "Transfer-Encoding" {
				resp.Header.Del(hh)
			}
		}
		if !keepAlive {
			resp.Close = true
		}
		err = resp.Write(c)
		resp.Body.Close()
		// If the upstream answered without consuming the whole request body
		// (e.g. 401/417 to an Expect request) neither connection is in a
		// known state any more: close both.
		var werr error
		select {
		case werr = <-wdone:
		case <-time.After(250 * time.Millisecond):
			werr = errRequestNotConsumed
		}
		if werr != nil {
			up.Close()
			up = nil
			return
		}
		if err != nil || resp.Close || !keepAlive {
			return
		}
		_ = c.SetReadDeadline(time.Now().Add(120 * time.Second))
		req, err = http.ReadRequest(br)
		if err != nil {
			return
		}
		if !h.authorized(req) {
			simpleResponse(c, http.StatusProxyAuthRequired, "Proxy-Authenticate: Basic realm=\"LightWarp\"\r\n")
			return
		}
		if req.Method == http.MethodConnect {
			h.connect(c, br, req, d)
			return
		}
	}
}

// bufferedConn replays bytes already read into a bufio.Reader.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) { return b.r.Read(p) }

func (b *bufferedConn) CloseWrite() error {
	if cw, ok := b.Conn.(closeWriter); ok {
		return cw.CloseWrite()
	}
	return b.Conn.Close()
}

var errRequestNotConsumed = errors.New("upstream answered before reading the request body")

// writeInterim relays a 1xx response (e.g. "100 Continue") to the client.
func writeInterim(c net.Conn, resp *http.Response) error {
	if _, err := io.WriteString(c, "HTTP/1.1 "+resp.Status+"\r\n"); err != nil {
		return err
	}
	if err := resp.Header.Write(c); err != nil {
		return err
	}
	_, err := io.WriteString(c, "\r\n")
	return err
}

// idleConn re-arms a deadline before every read and write.
type idleConn struct {
	net.Conn
	idle time.Duration
}

func (c *idleConn) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(c.idle))
	return c.Conn.Read(p)
}

func (c *idleConn) Write(p []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(c.idle))
	return c.Conn.Write(p)
}
