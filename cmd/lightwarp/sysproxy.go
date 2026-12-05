package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
)

// The desktop app's "Connect" points the system proxy at the pool and puts
// the previous settings back on "Disconnect". The settings that were there
// before are kept in a small file, so a crash can be undone later.

// sysproxySettings are the platform's proxy settings, as saved before LightWarp
// changed them.
type sysproxySettings map[string]string

type sysproxyBackup struct {
	HTTP     string           `json:"http"`
	Socks    string           `json:"socks,omitempty"`
	Previous sysproxySettings `json:"previous"`
}

// sysproxyStatus is printed by "lightwarp sysproxy status".
type sysproxyStatus struct {
	Enabled bool   `json:"enabled"`         // a manual proxy is on
	Server  string `json:"server"`          // the HTTP proxy in use
	Ours    bool   `json:"ours"`            // set by LightWarp and not yet restored
	HTTP    string `json:"http,omitempty"`  // what LightWarp set
	Socks   string `json:"socks,omitempty"` // what LightWarp set
}

// Hosts that never go through the proxy.
var sysproxyBypass = []string{"localhost", "127.0.0.0/8", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "*.local"}

func sysproxyBackupPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "lightwarp", "sysproxy.json"), nil
}

func readSysproxyBackup() (*sysproxyBackup, error) {
	path, err := sysproxyBackupPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b sysproxyBackup
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &b, nil
}

func cmdSysproxy(args []string) error {
	sub := "status"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		sub, args = args[0], args[1:]
	}
	fs, _ := flagSet("sysproxy " + sub)
	httpAddr := fs.String("http", "", "HTTP proxy to use, e.g. 127.0.0.1:41000")
	socksAddr := fs.String("socks", "", "SOCKS5 proxy to use where the system supports one")
	parse(fs, args)

	switch sub {
	case "status":
		st, err := sysproxyCurrent()
		if err != nil {
			return err
		}
		b, err := readSysproxyBackup()
		if err != nil {
			return err
		}
		if b != nil {
			st.Ours, st.HTTP, st.Socks = true, b.HTTP, b.Socks
		}
		out, _ := json.Marshal(st)
		fmt.Println(string(out))
		return nil
	case "on", "set":
		hp, err := netip.ParseAddrPort(*httpAddr)
		if err != nil {
			return fmt.Errorf("--http: %w", err)
		}
		var sp netip.AddrPort
		if *socksAddr != "" {
			if sp, err = netip.ParseAddrPort(*socksAddr); err != nil {
				return fmt.Errorf("--socks: %w", err)
			}
		}
		b, err := readSysproxyBackup()
		if err != nil {
			return err
		}
		if b == nil {
			prev, err := sysproxySave()
			if err != nil {
				return err
			}
			b = &sysproxyBackup{Previous: prev}
		}
		b.HTTP, b.Socks = hp.String(), ""
		if sp.IsValid() {
			b.Socks = sp.String()
		}
		path, err := sysproxyBackupPath()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		data, _ := json.MarshalIndent(b, "", "  ")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return err
		}
		if err := sysproxyApply(hp, sp); err != nil {
			_ = sysproxyRestore(b.Previous)
			_ = os.Remove(path)
			return err
		}
		fmt.Println("system proxy set to", hp)
		return nil
	case "off", "clear":
		b, err := readSysproxyBackup()
		if err != nil {
			return err
		}
		if b == nil {
			fmt.Println("the system proxy was not set by LightWarp")
			return nil
		}
		if err := sysproxyRestore(b.Previous); err != nil {
			return err
		}
		path, _ := sysproxyBackupPath()
		_ = os.Remove(path)
		fmt.Println("system proxy restored")
		return nil
	}
	return fmt.Errorf("unknown sysproxy command %q (status, on, off)", sub)
}
