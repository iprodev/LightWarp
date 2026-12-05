package sysvpn

import (
	"strconv"

	wgtun "github.com/iprodev/LightWarp/third_party/wireguard-go/tun"
)

const deviceName = "LightWarp"

const createHint = " (the VPN needs administrator rights and wintun.dll next to lightwarp.exe)"

func init() { wgtun.WintunTunnelType = "LightWarp" }

// nrptComment marks the DNS policy rule LightWarp adds.
const nrptComment = "LightWarp VPN"

func configure(_ string, index int, o Options) ([][]string, error) {
	log := o.Log
	idx := strconv.Itoa(index)
	if err := run("netsh", "interface", "ipv4", "set", "address", "name="+idx, "source=static",
		"address="+Addr4.Addr().String(), "mask=255.255.255.252", "gateway=none"); err != nil {
		return nil, err
	}
	v6 := run("netsh", "interface", "ipv6", "add", "address", "interface="+idx, "address="+Addr6.String(), "store=active") == nil
	for _, r := range o.Routes {
		family, hop := "ipv4", "0.0.0.0"
		if r.Addr().Is6() {
			if !v6 {
				continue
			}
			family, hop = "ipv6", "::"
		}
		err := run("netsh", "interface", family, "add", "route", "prefix="+r.String(), "interface="+idx,
			"nexthop="+hop, "metric=0", "store=active")
		if err != nil {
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
	// Our DNS servers first, then a policy that sends every name to them,
	// so Windows does not also ask the network's (possibly filtered) DNS.
	for i, s := range dnsStrings(false) {
		args := []string{"interface", "ipv4", "add", "dnsservers", "name=" + idx, "address=" + s, "index=" + strconv.Itoa(i+1), "validate=no"}
		if err := run("netsh", args...); err != nil {
			log.Warn("DNS server not set", "err", err)
		}
	}
	_ = run("netsh", "interface", "ipv4", "set", "interface", "interface="+idx, "metric=1")
	_ = run("netsh", "interface", "ipv6", "set", "interface", "interface="+idx, "metric=1")

	removeRule := []string{"powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-DnsClientNrptRule | Where-Object Comment -eq '" + nrptComment + "' | Remove-DnsClientNrptRule -Force"}
	_ = run(removeRule[0], removeRule[1:]...) // a leftover from a crash
	servers := ""
	for i, s := range dnsStrings(false) {
		if i > 0 {
			servers += ","
		}
		servers += "'" + s + "'"
	}
	add := "Add-DnsClientNrptRule -Namespace '.' -NameServers " + servers + " -Comment '" + nrptComment + "'"
	if err := run("powershell", "-NoProfile", "-NonInteractive", "-Command", add); err != nil {
		log.Warn("DNS policy not set; Windows may also ask the network's DNS servers", "err", err)
		return nil, nil
	}
	return [][]string{removeRule}, nil
}
