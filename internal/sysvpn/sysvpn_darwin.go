package sysvpn

import (
	"log/slog"
	"os/exec"
	"strings"
)

const deviceName = "utun"

const createHint = " (the VPN needs administrator rights)"

func configure(name string, _ int, o Options) ([][]string, error) {
	log := o.Log
	if err := run("ifconfig", name, "inet", Addr4.Addr().String(), Peer4.String(), "netmask", "255.255.255.252", "up"); err != nil {
		return nil, err
	}
	v6 := run("ifconfig", name, "inet6", Addr6.Addr().String(), "prefixlen", "126") == nil
	for _, r := range o.Routes {
		family := "-inet"
		if r.Addr().Is6() {
			if !v6 {
				continue
			}
			family = "-inet6"
		}
		if err := run("route", "-q", "-n", "add", family, r.String(), "-interface", name); err != nil {
			if r.Addr().Is6() {
				log.Warn("IPv6 route not added; IPv6 stays outside the VPN", "err", err)
				continue
			}
			return nil, err
		}
	}
	if o.KeepDNS {
		return nil, nil
	}
	return setDNS(log), nil
}

// setDNS points every network service at the tunnel's DNS servers and
// returns the commands that put the old ones back.
func setDNS(log *slog.Logger) [][]string {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		log.Warn("DNS not moved into the VPN", "err", err)
		return nil
	}
	var undo [][]string
	servers := append(dnsStrings(false), dnsStrings(true)...)
	for _, svc := range strings.Split(string(out), "\n")[1:] {
		svc = strings.TrimSpace(svc)
		if svc == "" || strings.HasPrefix(svc, "*") {
			continue
		}
		prev, err := exec.Command("networksetup", "-getdnsservers", svc).Output()
		if err != nil {
			continue
		}
		old := strings.Fields(string(prev))
		if len(old) == 0 || strings.Contains(string(prev), "aren't any") {
			old = []string{"Empty"}
		}
		if err := run("networksetup", append([]string{"-setdnsservers", svc}, servers...)...); err != nil {
			log.Warn("DNS not moved into the VPN", "service", svc, "err", err)
			continue
		}
		undo = append(undo, append([]string{"networksetup", "-setdnsservers", svc}, old...))
	}
	return undo
}
