package warp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ImportFile reads accounts from a file. Supported formats:
//
//   - WireGuard .conf (wgcf-profile.conf, warp-plus/Hiddify exports, ...);
//     a non-standard "Reserved = 1,2,3" line is honoured
//   - wgcf-account.toml (needs client, the config is fetched from the API)
//   - LightWarp accounts.json
func ImportFile(ctx context.Context, path string, client *Client) ([]*Account, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(data)
	switch {
	case bytes.HasPrefix(trimmed, []byte("{")):
		var f storeFile
		if err := json.Unmarshal(trimmed, &f); err != nil {
			return nil, err
		}
		if len(f.Accounts) == 0 {
			return nil, errors.New("no accounts in JSON file")
		}
		return f.Accounts, nil
	case bytes.Contains(data, []byte("[Interface]")) || bytes.Contains(data, []byte("[interface]")):
		a, err := ParseWireGuardConf(data)
		if err != nil {
			return nil, err
		}
		return []*Account{a}, nil
	case bytes.Contains(data, []byte("access_token")) && bytes.Contains(data, []byte("device_id")):
		if client == nil {
			return nil, errors.New("importing wgcf-account.toml needs API access")
		}
		a, err := parseWgcfAccount(data)
		if err != nil {
			return nil, err
		}
		if err := client.Refresh(ctx, a); err != nil {
			return nil, fmt.Errorf("fetch config for %s: %w", a.Short(), err)
		}
		return []*Account{a}, nil
	}
	return nil, errors.New("unrecognised file format (expected WireGuard .conf, wgcf-account.toml or accounts.json)")
}

// ParseWireGuardConf parses a WireGuard INI configuration.
func ParseWireGuardConf(data []byte) (*Account, error) {
	a := &Account{Source: "imported", CreatedAt: time.Now().UTC()}
	section := ""
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.Trim(line, "[] "))
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch section + "." + k {
		case "interface.privatekey":
			key, err := ParseKey(v)
			if err != nil {
				return nil, fmt.Errorf("PrivateKey: %w", err)
			}
			a.PrivateKey = key
		case "interface.address":
			for _, part := range strings.Split(v, ",") {
				part = strings.TrimSpace(part)
				ip, _, _ := strings.Cut(part, "/")
				if strings.Contains(ip, ":") {
					a.AddressV6 = ip
				} else if ip != "" {
					a.AddressV4 = ip
				}
			}
		case "peer.publickey":
			key, err := ParseKey(v)
			if err != nil {
				return nil, fmt.Errorf("PublicKey: %w", err)
			}
			a.PeerKey = key
		case "peer.endpoint":
			a.Endpoint = v
		case "peer.reserved", "interface.reserved":
			r, err := parseReserved(v)
			if err != nil {
				return nil, err
			}
			a.ClientID = base64.StdEncoding.EncodeToString(r[:])
		}
	}
	if a.PrivateKey.IsZero() {
		return nil, errors.New("missing [Interface] PrivateKey")
	}
	if a.AddressV4 == "" && a.AddressV6 == "" {
		return nil, errors.New("missing [Interface] Address")
	}
	if a.PeerKey.IsZero() {
		a.PeerKey, _ = ParseKey(DefaultPeerPublicKey)
	}
	return a, nil
}

func parseReserved(v string) ([3]byte, error) {
	var r [3]byte
	v = strings.Trim(strings.TrimSpace(v), "[]")
	if parts := strings.Split(v, ","); len(parts) == 3 {
		for i, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n < 0 || n > 255 {
				return r, fmt.Errorf("bad Reserved value %q", v)
			}
			r[i] = byte(n)
		}
		return r, nil
	}
	b, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(b) < 3 {
		return r, fmt.Errorf("bad Reserved value %q", v)
	}
	copy(r[:], b)
	return r, nil
}

func parseWgcfAccount(data []byte) (*Account, error) {
	a := &Account{Source: "registered", CreatedAt: time.Now().UTC()}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `'"`)
		switch k {
		case "access_token":
			a.Token = v
		case "device_id":
			a.ID = v
		case "license_key":
			a.License = v
		case "private_key":
			key, err := ParseKey(v)
			if err != nil {
				return nil, fmt.Errorf("private_key: %w", err)
			}
			a.PrivateKey = key
		}
	}
	if a.Token == "" || a.ID == "" || a.PrivateKey.IsZero() {
		return nil, errors.New("wgcf-account.toml is missing access_token, device_id or private_key")
	}
	return a, nil
}
