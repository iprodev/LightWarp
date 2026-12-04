package warp

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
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

	// Tunnel is the tunnel type the device is enrolled for at Cloudflare:
	// "" (WireGuard) or "masque". A device has one key at a time, so an
	// account enrolled for MASQUE must be re-enrolled before WireGuard works.
	Tunnel string `json:"tunnel,omitempty"`
	// MasqueKey is our ECDSA P-256 key for MASQUE (base64 SEC 1 DER).
	MasqueKey string `json:"masque_private_key,omitempty"`
	// MasquePeerKey is the MASQUE endpoint's public key (PEM); the
	// endpoint's TLS certificate is pinned to it.
	MasquePeerKey    string `json:"masque_peer_key,omitempty"`
	MasqueEndpoint   string `json:"masque_endpoint,omitempty"`    // IPv4 address of the MASQUE endpoint
	MasqueEndpointV6 string `json:"masque_endpoint_v6,omitempty"` // IPv6 address
}

// Tunnel types an account can be enrolled for.
const (
	TunnelWireGuard = "wireguard"
	TunnelMASQUE    = "masque"
)

// OnMASQUE reports whether the device is currently enrolled for MASQUE.
func (a *Account) OnMASQUE() bool { return a.Tunnel == TunnelMASQUE }

// MasqueReady reports whether the account can bring up a MASQUE tunnel
// without talking to the API first.
func (a *Account) MasqueReady() bool {
	if !a.OnMASQUE() {
		return false
	}
	_, err1 := a.MasquePrivateKey()
	_, err2 := a.MasquePeerPublicKey()
	return err1 == nil && err2 == nil
}

// CanEnroll reports whether the API credentials needed to switch the
// device between WireGuard and MASQUE are present.
func (a *Account) CanEnroll() bool { return a.ID != "" && a.Token != "" }

// MasquePrivateKey decodes MasqueKey.
func (a *Account) MasquePrivateKey() (*ecdsa.PrivateKey, error) {
	if a.MasqueKey == "" {
		return nil, errors.New("no MASQUE key")
	}
	der, err := base64.StdEncoding.DecodeString(a.MasqueKey)
	if err != nil {
		return nil, fmt.Errorf("MASQUE key: %w", err)
	}
	k, err := x509.ParseECPrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("MASQUE key: %w", err)
	}
	return k, nil
}

// MasquePeerPublicKey decodes MasquePeerKey (PEM or base64 DER).
func (a *Account) MasquePeerPublicKey() (*ecdsa.PublicKey, error) {
	return ParseECPublicKey(a.MasquePeerKey)
}

// ParseECPublicKey parses an ECDSA public key in PEM or base64 PKIX DER.
func ParseECPublicKey(s string) (*ecdsa.PublicKey, error) {
	if s == "" {
		return nil, errors.New("no MASQUE endpoint key")
	}
	der := []byte(nil)
	if b, _ := pem.Decode([]byte(s)); b != nil {
		der = b.Bytes
	} else if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		der = raw
	} else {
		return nil, errors.New("MASQUE endpoint key is neither PEM nor base64")
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("MASQUE endpoint key: %w", err)
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("MASQUE endpoint key is %T, not ECDSA", pub)
	}
	return ec, nil
}

// NewMasqueKey creates a P-256 key and returns it with its encodings: the
// private key for MasqueKey and the public key (PKIX DER) for enrollment.
func NewMasqueKey() (priv *ecdsa.PrivateKey, encoded string, pubDER []byte, err error) {
	priv, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", nil, err
	}
	der, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, "", nil, err
	}
	pubDER, err = x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, "", nil, err
	}
	return priv, base64.StdEncoding.EncodeToString(der), pubDER, nil
}

// Validate reports why an account cannot be used. Broken entries (for
// example hand-edited accounts.json files) are skipped instead of crashing
// the service.
func (a *Account) Validate() error {
	if a == nil {
		return errors.New("empty entry")
	}
	if a.PrivateKey.IsZero() {
		return errors.New("private_key is missing")
	}
	if _, err := a.Addresses(); err != nil {
		return err
	}
	switch a.Tunnel {
	case "", TunnelWireGuard:
		// A missing peer key is filled in with Cloudflare's (normalize).
	case TunnelMASQUE:
		if _, err := a.MasquePrivateKey(); err != nil && !a.CanEnroll() {
			return err
		}
		if _, err := a.MasquePeerPublicKey(); err != nil && !a.CanEnroll() {
			return err
		}
	default:
		return fmt.Errorf("unknown tunnel type %q", a.Tunnel)
	}
	return nil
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
	if a == nil {
		return "-"
	}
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
	if a.PeerKey.IsZero() {
		a.PeerKey, _ = ParseKey(DefaultPeerPublicKey)
	}
	if a.Tunnel == TunnelWireGuard {
		a.Tunnel = ""
	}
}
