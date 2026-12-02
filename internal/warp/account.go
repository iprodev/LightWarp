package warp

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"time"
)

const (
	// DefaultPeerPublicKey is the public key of Cloudflare's WARP WireGuard servers.
	DefaultPeerPublicKey = "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="
	// DefaultEndpointHost is the hostname the official client connects to.
	DefaultEndpointHost = "engage.cloudflareclient.com"
	// DefaultEndpoint is a stable anycast address of the WARP edge.
	DefaultEndpoint = "162.159.192.1:2408"
)

// Account is everything LightWarp needs to bring up one WARP tunnel.
type Account struct {
	ID          string    `json:"id"`                  // Cloudflare device (registration) id
	Token       string    `json:"token,omitempty"`     // API bearer token (empty for imported .conf files)
	PrivateKey  Key       `json:"private_key"`         // our WireGuard private key
	PeerKey     Key       `json:"peer_public_key"`     // Cloudflare's WireGuard public key
	ClientID    string    `json:"client_id,omitempty"` // base64, its 3 bytes go into the "reserved" header field
	AddressV4   string    `json:"address_v4"`          // tunnel IPv4, e.g. 172.16.0.2
	AddressV6   string    `json:"address_v6,omitempty"`
	Endpoint    string    `json:"endpoint,omitempty"`    // preferred endpoint from Cloudflare or the imported file
	EndpointV6  string    `json:"endpoint_v6,omitempty"` // IPv6 endpoint from Cloudflare (used on IPv6-only hosts)
	AccountType string    `json:"account_type,omitempty"`
	License     string    `json:"license,omitempty"`
	WarpPlus    bool      `json:"warp_plus,omitempty"`
	Source      string    `json:"source"` // "registered" or "imported"
	CreatedAt   time.Time `json:"created_at"`
	Disabled    bool      `json:"disabled,omitempty"`
}

// Reserved returns the three bytes Cloudflare expects in the reserved field of
// every WireGuard message, decoded from client_id.
func (a *Account) Reserved() ([3]byte, bool) {
	var r [3]byte
	if a.ClientID == "" {
		return r, false
	}
	b, err := base64.StdEncoding.DecodeString(a.ClientID)
	if err != nil || len(b) < 3 {
		return r, false
	}
	copy(r[:], b[:3])
	return r, true
}

// Addresses returns the parsed tunnel addresses.
func (a *Account) Addresses() ([]netip.Addr, error) {
	var out []netip.Addr
	for _, s := range []string{a.AddressV4, a.AddressV6} {
		if s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err == nil {
			out = append(out, p.Addr())
			continue
		}
		ip, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("account %s: bad address %q", a.Short(), s)
		}
		out = append(out, ip)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("account %s has no tunnel address", a.Short())
	}
	return out, nil
}

// Short is a compact identifier for logs.
func (a *Account) Short() string {
	if len(a.ID) >= 8 {
		return a.ID[:8]
	}
	if a.ID != "" {
		return a.ID
	}
	return a.PrivateKey.Public().String()[:8]
}

// CanReplace reports whether LightWarp may throw this account away and
// register a fresh one when it keeps failing. Only free accounts it
// registered itself qualify; imported, WARP+ and team accounts never do.
func (a *Account) CanReplace() bool {
	return a.Source == "registered" && !a.WarpPlus && (a.AccountType == "" || a.AccountType == "free")
}

// IsPlus tells WARP+ apart from free accounts. The API's "warp_plus" field
// cannot be used: Cloudflare sets it to true on every new free account.
func IsPlus(accountType string, premiumData int64) bool {
	switch accountType {
	case "limited", "unlimited":
		return true
	}
	return premiumData > 0
}

// normalize repairs data written by v0.1.0, which trusted "warp_plus" and
// marked every free account as WARP+.
func (a *Account) normalize() {
	if a.AccountType == "free" {
		a.WarpPlus = false
	}
}
