// Package netutil holds small networking helpers shared by LightWarp packages.
package netutil

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"
)

// BootstrapDNS are used when the system resolver is missing or broken
// (Android/Termux without /etc/resolv.conf, filtered resolvers, etc.).
var BootstrapDNS = []string{"1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53"}

var fallbackResolver = &net.Resolver{
	PreferGo: true,
	Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := Dialer()
		var lastErr error
		for _, srv := range BootstrapDNS {
			c, err := d.DialContext(ctx, network, srv)
			if err == nil {
				return c, nil
			}
			lastErr = err
		}
		return nil, lastErr
	},
}

// LookupBootstrap resolves host with the public DNS servers only.
func LookupBootstrap(ctx context.Context, host string) ([]netip.Addr, error) {
	addrs, err := fallbackResolver.LookupNetIP(ctx, "ip", host)
	return unmapAll(addrs), err
}

// LookupIP resolves host with the system resolver and falls back to public
// DNS servers when that fails.
func LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	ctx1, cancel := context.WithTimeout(ctx, 5*time.Second)
	addrs, err := net.DefaultResolver.LookupNetIP(ctx1, "ip", host)
	cancel()
	if err == nil && len(addrs) > 0 {
		return unmapAll(addrs), nil
	}
	addrs, err2 := fallbackResolver.LookupNetIP(ctx, "ip", host)
	if err2 == nil && len(addrs) > 0 {
		return unmapAll(addrs), nil
	}
	if err == nil {
		err = err2
	}
	if err == nil {
		err = errors.New("no addresses found for " + host)
	}
	return nil, err
}

// ResolveAddrPort turns "host:port" into an IP endpoint, preferring IPv4
// unless preferV6 is set.
func ResolveAddrPort(ctx context.Context, hostport string, preferV6 bool) (netip.AddrPort, error) {
	if ap, err := netip.ParseAddrPort(hostport); err == nil {
		return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()), nil
	}
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return netip.AddrPort{}, err
	}
	p, err := net.LookupPort("udp", port)
	if err != nil {
		return netip.AddrPort{}, err
	}
	ips, err := LookupIP(ctx, host)
	if err != nil {
		return netip.AddrPort{}, err
	}
	ips = SortByPreference(ips, preferV6)
	return netip.AddrPortFrom(ips[0], uint16(p)), nil
}

// SortByPreference returns ips with the preferred family first, keeping the
// relative order inside each family.
func SortByPreference(ips []netip.Addr, preferV6 bool) []netip.Addr {
	out := make([]netip.Addr, 0, len(ips))
	for _, want6 := range []bool{preferV6, !preferV6} {
		for _, ip := range ips {
			if is6 := ip.Is6() && !ip.Is4In6(); is6 == want6 {
				out = append(out, ip)
			}
		}
	}
	return out
}

// DialDirect dials using the fallback-capable resolver.
func DialDirect(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	d := Dialer()
	if _, err := netip.ParseAddr(host); err == nil {
		return d.DialContext(ctx, network, address)
	}
	ips, err := LookupIP(ctx, host)
	if err != nil {
		return nil, err
	}
	lastErr := errors.New("no usable address for " + host)
	for _, ip := range SortByPreference(ips, false) {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func unmapAll(in []netip.Addr) []netip.Addr {
	for i := range in {
		in[i] = in[i].Unmap()
	}
	return in
}

// OutboundIP returns the source address the host uses to reach the Internet
// (IPv4 first, then IPv6). No packet is sent.
func OutboundIP() (netip.Addr, error) {
	var lastErr error
	for _, target := range []string{"1.1.1.1:53", "[2606:4700:4700::1111]:53"} {
		c, err := Dialer().Dial("udp", target)
		if err != nil {
			lastErr = err
			continue
		}
		ap := c.LocalAddr().(*net.UDPAddr).AddrPort()
		c.Close()
		if ip := ap.Addr().Unmap(); ip.IsValid() && !ip.IsUnspecified() {
			return ip, nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no outbound address")
	}
	return netip.Addr{}, lastErr
}

// HostFamilies reports whether the host has an IPv4 and/or IPv6 route to the
// Internet (checked without sending packets).
func HostFamilies() (v4, v6 bool) {
	if c, err := Dialer().Dial("udp4", "1.1.1.1:53"); err == nil {
		c.Close()
		v4 = true
	}
	if c, err := Dialer().Dial("udp6", "[2606:4700:4700::1111]:53"); err == nil {
		c.Close()
		v6 = true
	}
	return
}
