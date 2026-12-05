//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/tun"
)

// serveVPN lets the app use the pool as a VPN. The app (Android's
// VpnService) connects to a unix socket, sends the TUN file descriptor with
// SCM_RIGHTS and an optional "mtu=N", and keeps the connection open for as
// long as the VPN should run. Closing it, or a new VPN, ends the old one.
func serveVPN(ctx context.Context, path string, p *pool.Pool, log *slog.Logger) error {
	_ = os.Remove(path)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return fmt.Errorf("vpn socket: %w", err)
	}
	ln.SetUnlinkOnClose(true)
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		return fmt.Errorf("vpn socket: %w", err)
	}
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	go func() {
		var mu sync.Mutex
		var cur *net.UnixConn
		for {
			c, err := ln.AcceptUnix()
			if err != nil {
				mu.Lock()
				if cur != nil {
					cur.Close()
				}
				mu.Unlock()
				return
			}
			mu.Lock()
			if cur != nil {
				cur.Close()
			}
			cur = c
			mu.Unlock()
			go handleVPN(c, p, log)
		}
	}()
	log.Info("waiting for the app's VPN", "socket", path)
	return nil
}

func handleVPN(c *net.UnixConn, p *pool.Pool, log *slog.Logger) {
	defer c.Close()
	fail := func(err error) {
		log.Warn("VPN not started", "err", err)
		fmt.Fprintf(c, "error: %v\n", err)
	}
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	buf := make([]byte, 128)
	oob := make([]byte, syscall.CmsgSpace(4*4))
	n, oobn, _, _, err := c.ReadMsgUnix(buf, oob)
	if err != nil {
		fail(err)
		return
	}
	fd, err := receivedFD(oob[:oobn])
	if err != nil {
		fail(err)
		return
	}
	mtu := 1500
	for _, f := range strings.Fields(string(buf[:n])) {
		if v, ok := strings.CutPrefix(f, "mtu="); ok {
			if m, err := strconv.Atoi(v); err == nil && m >= 576 && m <= 65535 {
				mtu = m
			}
		}
	}
	// Non-blocking, so closing the file wakes a pending read.
	if err := syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		fail(err)
		return
	}
	dev := os.NewFile(uintptr(fd), "tun")
	t, err := tun.Start(dev, tun.Options{MTU: mtu, Pick: p.Picker(), Idle: p.IdleTimeout, Log: log})
	if err != nil {
		dev.Close()
		fail(err)
		return
	}
	p.SetVPN(t)
	log.Info("VPN connected", "mtu", mtu)
	_ = c.SetReadDeadline(time.Time{})
	fmt.Fprintf(c, "ok\n")

	closed := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, c)
		close(closed)
	}()
	select {
	case <-closed:
	case <-t.Done():
	}
	p.ClearVPN(t)
	_ = t.Close()
	st := t.Stats()
	log.Info("VPN disconnected", "sent", st.RxBytes, "received", st.TxBytes, "err", t.Err())
}

// receivedFD returns the first file descriptor of an SCM_RIGHTS message and
// closes any others.
func receivedFD(oob []byte) (int, error) {
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return -1, err
	}
	fd := -1
	for _, m := range msgs {
		fds, err := syscall.ParseUnixRights(&m)
		if err != nil {
			continue
		}
		for _, f := range fds {
			if fd < 0 {
				fd = f
			} else {
				syscall.Close(f)
			}
		}
	}
	if fd < 0 {
		return -1, errors.New("no TUN file descriptor in the message")
	}
	return fd, nil
}
