//go:build linux && !android

package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
)

// Linux desktops keep the proxy in GNOME's settings (also read by Chrome,
// Firefox and most GTK programs). KDE has its own and is not handled.

const gnomeProxy = "org.gnome.system.proxy"

func gsettings(args ...string) (string, error) {
	out, err := exec.Command("gsettings", args...).CombinedOutput()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("gsettings is missing: set the system proxy by hand in your desktop's network settings")
		}
		return "", fmt.Errorf("gsettings %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

var gnomeKeys = [][2]string{
	{gnomeProxy, "mode"}, {gnomeProxy, "ignore-hosts"},
	{gnomeProxy + ".http", "host"}, {gnomeProxy + ".http", "port"},
	{gnomeProxy + ".https", "host"}, {gnomeProxy + ".https", "port"},
	{gnomeProxy + ".socks", "host"}, {gnomeProxy + ".socks", "port"},
}

func sysproxyCurrent() (sysproxyStatus, error) {
	mode, err := gsettings("get", gnomeProxy, "mode")
	if err != nil {
		return sysproxyStatus{}, err
	}
	st := sysproxyStatus{Enabled: strings.Trim(mode, "'") == "manual"}
	host, _ := gsettings("get", gnomeProxy+".http", "host")
	port, _ := gsettings("get", gnomeProxy+".http", "port")
	if h := strings.Trim(host, "'"); h != "" {
		st.Server = h + ":" + port
	}
	return st, nil
}

func sysproxySave() (sysproxySettings, error) {
	s := sysproxySettings{}
	for _, k := range gnomeKeys {
		v, err := gsettings("get", k[0], k[1])
		if err != nil {
			return nil, err
		}
		s[k[0]+" "+k[1]] = v
	}
	return s, nil
}

func quoteList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "'" + s + "'"
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func sysproxyApply(http, socks netip.AddrPort) error {
	set := func(schema, key, value string) error {
		_, err := gsettings("set", schema, key, value)
		return err
	}
	host, port := http.Addr().String(), strconv.Itoa(int(http.Port()))
	errs := []error{
		set(gnomeProxy+".http", "host", host), set(gnomeProxy+".http", "port", port),
		set(gnomeProxy+".https", "host", host), set(gnomeProxy+".https", "port", port),
		set(gnomeProxy, "ignore-hosts", quoteList(sysproxyBypass)),
	}
	if socks.IsValid() {
		errs = append(errs, set(gnomeProxy+".socks", "host", socks.Addr().String()),
			set(gnomeProxy+".socks", "port", strconv.Itoa(int(socks.Port()))))
	}
	errs = append(errs, set(gnomeProxy, "mode", "manual"))
	return errors.Join(errs...)
}

func sysproxyRestore(prev sysproxySettings) error {
	var errs []error
	for _, k := range gnomeKeys {
		v, ok := prev[k[0]+" "+k[1]]
		if !ok {
			if _, err := gsettings("reset", k[0], k[1]); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if _, err := gsettings("set", k[0], k[1], v); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
