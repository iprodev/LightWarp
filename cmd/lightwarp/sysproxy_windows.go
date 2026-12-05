package main

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const inetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func openInetSettings(access uint32) (registry.Key, error) {
	return registry.OpenKey(registry.CURRENT_USER, inetSettings, access)
}

func sysproxyCurrent() (sysproxyStatus, error) {
	k, err := openInetSettings(registry.QUERY_VALUE)
	if err != nil {
		return sysproxyStatus{}, err
	}
	defer k.Close()
	enable, _, _ := k.GetIntegerValue("ProxyEnable")
	server, _, _ := k.GetStringValue("ProxyServer")
	return sysproxyStatus{Enabled: enable == 1, Server: server}, nil
}

func sysproxySave() (sysproxySettings, error) {
	k, err := openInetSettings(registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	s := sysproxySettings{}
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil {
		s["ProxyEnable"] = strconv.FormatUint(v, 10)
	}
	for _, name := range []string{"ProxyServer", "ProxyOverride", "AutoConfigURL"} {
		if v, _, err := k.GetStringValue(name); err == nil {
			s[name] = v
		}
	}
	return s, nil
}

func sysproxyApply(http, _ netip.AddrPort) error {
	k, err := openInetSettings(registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	bypass := []string{"<local>"}
	for _, h := range sysproxyBypass {
		// WinINet takes wildcards, not prefixes.
		switch h {
		case "127.0.0.0/8":
			h = "127.*"
		case "10.0.0.0/8":
			h = "10.*"
		case "192.168.0.0/16":
			h = "192.168.*"
		case "169.254.0.0/16":
			h = "169.254.*"
		case "172.16.0.0/12":
			for i := 16; i < 32; i++ {
				bypass = append(bypass, "172."+strconv.Itoa(i)+".*")
			}
			continue
		case "::1":
			h = "[::1]"
		}
		bypass = append(bypass, h)
	}
	err = errors.Join(
		k.SetDWordValue("ProxyEnable", 1),
		k.SetStringValue("ProxyServer", http.String()),
		k.SetStringValue("ProxyOverride", strings.Join(bypass, ";")),
	)
	_ = k.DeleteValue("AutoConfigURL") // a PAC script would win over the proxy
	if err != nil {
		return err
	}
	return refreshInetSettings()
}

func sysproxyRestore(prev sysproxySettings) error {
	k, err := openInetSettings(registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	enable := uint64(0)
	if v, err := strconv.ParseUint(prev["ProxyEnable"], 10, 32); err == nil {
		enable = v
	}
	errs := []error{k.SetDWordValue("ProxyEnable", uint32(enable))}
	for _, name := range []string{"ProxyServer", "ProxyOverride", "AutoConfigURL"} {
		if v, ok := prev[name]; ok {
			errs = append(errs, k.SetStringValue(name, v))
		} else {
			_ = k.DeleteValue(name)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return refreshInetSettings()
}

// refreshInetSettings tells running programs to re-read the settings.
func refreshInetSettings() error {
	wininet := windows.NewLazySystemDLL("wininet.dll")
	set := wininet.NewProc("InternetSetOptionW")
	if err := set.Find(); err != nil {
		return err
	}
	const settingsChanged, refresh = 39, 37
	_, _, _ = set.Call(0, settingsChanged, 0, 0)
	_, _, _ = set.Call(0, refresh, 0, 0)
	return nil
}
