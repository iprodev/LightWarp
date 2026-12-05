package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
)

// macOS keeps proxies per network service (Wi-Fi, Ethernet, ...); LightWarp
// sets them on every enabled service.

func networksetup(args ...string) (string, error) {
	out, err := exec.Command("/usr/sbin/networksetup", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("networksetup %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func networkServices() ([]string, error) {
	out, err := networksetup("-listallnetworkservices")
	if err != nil {
		return nil, err
	}
	var svcs []string
	for _, l := range strings.Split(out, "\n")[1:] { // the first line is a note
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "*") { // * = disabled
			continue
		}
		svcs = append(svcs, l)
	}
	return svcs, nil
}

// proxyInfo parses "Enabled: Yes\nServer: x\nPort: n".
func proxyInfo(out string) (enabled bool, server, port string) {
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Enabled":
			enabled = v == "Yes"
		case "Server":
			server = v
		case "Port":
			port = v
		}
	}
	return
}

var proxyKinds = []string{"webproxy", "securewebproxy", "socksfirewallproxy"}

func sysproxyCurrent() (sysproxyStatus, error) {
	svcs, err := networkServices()
	if err != nil {
		return sysproxyStatus{}, err
	}
	for _, s := range svcs {
		out, err := networksetup("-getwebproxy", s)
		if err != nil {
			continue
		}
		if on, server, port := proxyInfo(out); on {
			return sysproxyStatus{Enabled: true, Server: server + ":" + port}, nil
		}
	}
	return sysproxyStatus{}, nil
}

func sysproxySave() (sysproxySettings, error) {
	svcs, err := networkServices()
	if err != nil {
		return nil, err
	}
	s := sysproxySettings{}
	for _, svc := range svcs {
		for _, kind := range proxyKinds {
			out, err := networksetup("-get"+kind, svc)
			if err != nil {
				return nil, err
			}
			on, server, port := proxyInfo(out)
			s[svc+"|"+kind] = fmt.Sprintf("%t|%s|%s", on, server, port)
		}
		if out, err := networksetup("-getproxybypassdomains", svc); err == nil {
			s[svc+"|bypass"] = strings.TrimSpace(out)
		}
	}
	return s, nil
}

func sysproxyApply(http, socks netip.AddrPort) error {
	svcs, err := networkServices()
	if err != nil {
		return err
	}
	var errs []error
	for _, svc := range svcs {
		host, port := http.Addr().String(), strconv.Itoa(int(http.Port()))
		for _, kind := range []string{"webproxy", "securewebproxy"} {
			if _, err := networksetup("-set"+kind, svc, host, port); err != nil {
				errs = append(errs, err)
			}
		}
		if socks.IsValid() {
			if _, err := networksetup("-setsocksfirewallproxy", svc, socks.Addr().String(), strconv.Itoa(int(socks.Port()))); err != nil {
				errs = append(errs, err)
			}
		}
		args := append([]string{"-setproxybypassdomains", svc}, sysproxyBypass...)
		if _, err := networksetup(args...); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func sysproxyRestore(prev sysproxySettings) error {
	svcs, err := networkServices()
	if err != nil {
		return err
	}
	var errs []error
	for _, svc := range svcs {
		for _, kind := range proxyKinds {
			on, server, port := false, "", ""
			if v, ok := prev[svc+"|"+kind]; ok {
				parts := strings.SplitN(v, "|", 3)
				if len(parts) == 3 {
					on, server, port = parts[0] == "true", parts[1], parts[2]
				}
			}
			if server != "" && port != "" && port != "0" {
				if _, err := networksetup("-set"+kind, svc, server, port); err != nil {
					errs = append(errs, err)
				}
			}
			state := "off"
			if on {
				state = "on"
			}
			if _, err := networksetup("-set"+kind+"state", svc, state); err != nil {
				errs = append(errs, err)
			}
		}
		if v, ok := prev[svc+"|bypass"]; ok && !strings.Contains(v, "There aren't any") {
			args := append([]string{"-setproxybypassdomains", svc}, strings.Fields(v)...)
			if _, err := networksetup(args...); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
