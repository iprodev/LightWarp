package netutil

import (
	"bufio"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
)

// DefaultInterface returns the interface of the IPv4 default route (or the
// IPv6 one when there is no IPv4 default), skipping the named interfaces.
func DefaultInterface(skip ...string) (*Iface, error) {
	name := defaultRoute("/proc/net/route", 0, 1, 7, 6, skip)
	if name == "" {
		name = defaultRoute6("/proc/net/ipv6_route", skip)
	}
	if name == "" {
		return nil, errors.New("no default route")
	}
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	return &Iface{Name: ifi.Name, Index: ifi.Index}, nil
}

func skipped(name string, skip []string) bool {
	for _, s := range skip {
		if s == name {
			return true
		}
	}
	return false
}

// defaultRoute reads /proc/net/route: Iface Destination Gateway Flags RefCnt
// Use Metric Mask ...
func defaultRoute(path string, ifc, dst, mask, metric int, skip []string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	best, bestMetric := "", -1
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 8 || fs[dst] != "00000000" || fs[mask] != "00000000" || skipped(fs[ifc], skip) {
			continue
		}
		m, err := strconv.Atoi(fs[metric])
		if err != nil {
			continue
		}
		if bestMetric < 0 || m < bestMetric {
			best, bestMetric = fs[ifc], m
		}
	}
	return best
}

// defaultRoute6 reads /proc/net/ipv6_route: dest dest_len src src_len
// next_hop metric refcnt use flags iface.
func defaultRoute6(path string, skip []string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	best, bestMetric := "", int64(-1)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 10 || fs[1] != "00" || strings.Trim(fs[0], "0") != "" || fs[9] == "lo" || skipped(fs[9], skip) {
			continue
		}
		if strings.Trim(fs[4], "0") == "" { // no gateway: not a real default
			continue
		}
		m, err := strconv.ParseInt(fs[5], 16, 64)
		if err != nil {
			continue
		}
		if bestMetric < 0 || m < bestMetric {
			best, bestMetric = fs[9], m
		}
	}
	return best
}
