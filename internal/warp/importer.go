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
//   - LightWarp accounts.json; broken entries are skipped and reported in
//     the returned error, which is then a *SkippedError
//   - a MASQUE client config.json (private_key, endpoint_pub_key, ...)
func ImportFile(ctx context.Context, path string, client *Client) ([]*Account, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ImportData(ctx, data, client)
}

// ImportData reads accounts from the contents of a file in one of the
// formats ImportFile accepts.
func ImportData(ctx context.Context, data []byte, client *Client) ([]*Account, error) {
	trimmed := bytes.TrimSpace(data)
	switch {
	case bytes.HasPrefix(trimmed, []byte("{")) && bytes.Contains(trimmed, []byte(`"endpoint_pub_key"`)):
		a, err := parseMasqueConfig(trimmed)
		if err != nil {
			return nil, err
		}
		return []*Account{a}, nil
	case bytes.HasPrefix(trimmed, []byte("{")):
		var f storeFile
		if err := json.Unmarshal(trimmed, &f); err != nil {
			return nil, err
		}
		var good []*Account
		skipped := &SkippedError{}
		for i, a := range f.Accounts {
			if err := a.Validate(); err != nil {
				skipped.Entries = append(skipped.Entries, fmt.Sprintf("entry %d: %v", i+1, err))
				continue
			}
			a.normalize()
			good = append(good, a)
		}
		if len(good) == 0 {
			if len(skipped.Entries) > 0 {
				return nil, fmt.Errorf("no usable accounts in JSON file (%s)", strings.Join(skipped.Entries, "; "))
			}
			return nil, errors.New("no accounts in JSON file")
		}
		if len(skipped.Entries) > 0 {
			return good, skipped
		}
		return good, nil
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

// SkippedError reports entries of an import that were left out; the other
// accounts were imported.
type SkippedError struct{ Entries []string }

func (e *SkippedError) Error() string {
	return fmt.Sprintf("skipped %d broken entr%s: %s", len(e.Entries), map[bool]string{true: "y", false: "ies"}[len(e.Entries) == 1], strings.Join(e.Entries, "; "))
}

// parseMasqueConfig reads the config.json of a MASQUE client: an enrolled
// device with its ECDSA key. A fresh WireGuard key is generated as the
// account's identity; WireGuard only works after re-enrolling it, which
// LightWarp does when the access token is present.
func parseMasqueConfig(data []byte) (*Account, error) {
	var c struct {
		PrivateKey     string `json:"private_key"`
		EndpointV4     string `json:"endpoint_v4"`
		EndpointV6     string `json:"endpoint_v6"`
		EndpointPubKey string `json:"endpoint_pub_key"`
		License        string `json:"license"`
		ID             string `json:"id"`
		AccessToken    string `json:"access_token"`
		IPv4           string `json:"ipv4"`
		IPv6           string `json:"ipv6"`
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	wgKey, err := NewPrivateKey()
	if err != nil {
		return nil, err
	}
	a := &Account{
		ID: c.ID, Token: c.AccessToken, PrivateKey: wgKey, License: c.License,
		AddressV4: c.IPv4, AddressV6: c.IPv6, Source: "imported", CreatedAt: time.Now().UTC(),
		Tunnel: TunnelMASQUE, MasqueKey: c.PrivateKey, MasquePeerKey: c.EndpointPubKey,
		MasqueEndpoint: hostOnly(c.EndpointV4), MasqueEndpointV6: hostOnly(c.EndpointV6),
	}
	a.PeerKey, _ = ParseKey(DefaultPeerPublicKey)
	if _, err := a.MasquePrivateKey(); err != nil {
		return nil, err
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if !a.MasqueReady() {
		return nil, errors.New("MASQUE config is missing private_key or endpoint_pub_key")
	}
	return a, nil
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
