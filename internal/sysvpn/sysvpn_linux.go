//go:build linux && !android

package sysvpn

import "os/exec"

const deviceName = "lightwarp0"

const createHint = " (the VPN needs root or CAP_NET_ADMIN)"

func configure(name string, _ int, o Options) ([][]string, error) {
	log := o.Log
	if err := run("ip", "addr", "add", Addr4.String(), "dev", name); err != nil {
		return nil, err
	}
	v6 := run("ip", "-6", "addr", "add", Addr6.String(), "dev", name) == nil
	if err := run("ip", "link", "set", name, "up"); err != nil {
		return nil, err
	}
	for _, r := range o.Routes {
		if r.Addr().Is6() {
			if !v6 {
				continue
			}
			if err := run("ip", "-6", "route", "add", r.String(), "dev", name); err != nil {
				log.Warn("IPv6 route not added; IPv6 stays outside the VPN", "err", err)
			}
			continue
		}
		if err := run("ip", "route", "add", r.String(), "dev", name); err != nil {
			return nil, err
		}
	}
	// DNS through the tunnels where systemd-resolved runs; the settings go
	// away with the device.
	if o.KeepDNS {
		return nil, nil
	}
	if _, err := exec.LookPath("resolvectl"); err == nil {
		args := append([]string{"dns", name}, dnsStrings(false)...)
		if v6 {
			args = append(args, dnsStrings(true)...)
		}
		err := run("resolvectl", args...)
		if err == nil {
			err = run("resolvectl", "domain", name, "~.")
		}
		if err == nil {
			_ = run("resolvectl", "default-route", name, "true")
		}
		if err != nil {
			log.Warn("DNS not moved into the VPN", "err", err)
		}
	} else {
		log.Warn("resolvectl not found: DNS queries keep using the system's DNS servers")
	}
	return nil, nil
}
