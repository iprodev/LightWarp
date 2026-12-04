package warp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	utls "github.com/refraction-networking/utls"

	"github.com/iprodev/LightWarp/internal/netutil"
)

const (
	DefaultAPIURL     = "https://api.cloudflareclient.com"
	DefaultAPIVersion = "v0a5641"
	userAgent         = "1.1.1.1/6.38.9-5641 (Android 16.0.0)"
	clientVersion     = "a-6.38.9-5641"
)

// BaseURL is where NewClient sends API requests (tests point it elsewhere).
var BaseURL = DefaultAPIURL

// ErrRateLimited is returned when Cloudflare answers 429. Cloudflare allows
// roughly half a dozen registrations per burst from one IP.
var ErrRateLimited = errors.New("cloudflare API rate limit (HTTP 429)")

// APIError is a non-2xx answer from the WARP API.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	body := strings.TrimSpace(e.Body)
	if len(body) > 200 {
		body = body[:200] + "..."
	}
	return fmt.Sprintf("cloudflare API: HTTP %d: %s", e.Status, body)
}

// DialFunc dials a TCP connection. It lets registration run through an
// already working tunnel when the API is filtered on the host network.
type DialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// Client talks to the consumer WARP API the same way the Android app does.
type Client struct {
	BaseURL string
	Version string
	Model   string
	hc      *http.Client
}

// NewClient returns an API client. dial may be nil for a direct connection.
func NewClient(dial DialFunc) *Client {
	if dial == nil {
		dial = netutil.DialDirect
	}
	c := &Client{BaseURL: BaseURL, Version: DefaultAPIVersion, Model: "PC"}
	sessions := utls.NewLRUClientSessionCache(8)
	tr := &http.Transport{
		DialContext: dial,
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			raw, err := dial(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			host, _, _ := net.SplitHostPort(addr)
			conn, err := androidTLS(ctx, raw, host, sessions)
			if err != nil {
				raw.Close()
				return nil, err
			}
			return conn, nil
		},
		ForceAttemptHTTP2:   false,
		MaxIdleConns:        4,
		IdleConnTimeout:     30 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
	}
	c.hc = &http.Client{Transport: tr, Timeout: 30 * time.Second}
	return c
}

// androidTLS performs a TLS 1.2 handshake whose ClientHello matches the
// Android 1.1.1.1 app; the API rejects the default Go fingerprint.
func androidTLS(ctx context.Context, raw net.Conn, serverName string, cache utls.ClientSessionCache) (net.Conn, error) {
	cfg := &utls.Config{
		ServerName:         serverName,
		ClientSessionCache: cache,
		MinVersion:         utls.VersionTLS12,
		MaxVersion:         utls.VersionTLS12,
		NextProtos:         []string{"http/1.1"},
	}
	uc := utls.UClient(raw, cfg, utls.HelloCustom)
	if err := uc.ApplyPreset(androidHelloSpec()); err != nil {
		return nil, err
	}
	uc.HandshakeState.Hello.SessionId = nil
	if err := uc.BuildHandshakeState(); err != nil {
		return nil, err
	}
	for _, ext := range uc.Extensions {
		if t, ok := ext.(*utls.SessionTicketExtension); ok && len(t.Ticket) > 0 {
			sid := make([]byte, 32)
			_, _ = rand.Read(sid)
			uc.HandshakeState.Hello.SessionId = sid
			if err := uc.MarshalClientHello(); err != nil {
				return nil, err
			}
		}
	}
	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := uc.HandshakeContext(hctx); err != nil {
		return nil, fmt.Errorf("TLS handshake with WARP API: %w", err)
	}
	return uc, nil
}

func androidHelloSpec() *utls.ClientHelloSpec {
	return &utls.ClientHelloSpec{
		TLSVersMin: utls.VersionTLS12,
		TLSVersMax: utls.VersionTLS12,
		CipherSuites: []uint16{
			utls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			utls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		},
		CompressionMethods: []uint8{0},
		Extensions: []utls.TLSExtension{
			&utls.SNIExtension{},
			&utls.ExtendedMasterSecretExtension{},
			&utls.RenegotiationInfoExtension{Renegotiation: utls.RenegotiateNever},
			&utls.SupportedCurvesExtension{Curves: []utls.CurveID{utls.X25519, utls.CurveP256, utls.CurveP384}},
			&utls.SupportedPointsExtension{SupportedPoints: []uint8{0}},
			&utls.SessionTicketExtension{},
			&utls.ALPNExtension{AlpnProtocols: []string{"http/1.1"}},
			&utls.StatusRequestExtension{},
			&utls.SignatureAlgorithmsExtension{SupportedSignatureAlgorithms: []utls.SignatureScheme{
				utls.ECDSAWithP256AndSHA256, utls.PSSWithSHA256, utls.PKCS1WithSHA256,
				utls.ECDSAWithP384AndSHA384, utls.PSSWithSHA384, utls.PKCS1WithSHA384,
				utls.PSSWithSHA512, utls.PKCS1WithSHA512, utls.PKCS1WithSHA1,
			}},
			&utls.UtlsPaddingExtension{GetPaddingLen: utls.BoringPaddingStyle},
		},
	}
}

// --- wire types --------------------------------------------------------

type apiAccount struct {
	ID          string `json:"id"`
	AccountType string `json:"account_type"`
	License     string `json:"license"`
	WarpPlus    bool   `json:"warp_plus"` // true even for free accounts; see IsPlus
	PremiumData int64  `json:"premium_data"`
	Quota       int64  `json:"quota"`
}

type apiDevice struct {
	ID      string     `json:"id"`
	Token   string     `json:"token"`
	Account apiAccount `json:"account"`
	Config  struct {
		ClientID string `json:"client_id"`
		Peers    []struct {
			PublicKey string `json:"public_key"`
			Endpoint  struct {
				Host  string `json:"host"`
				V4    string `json:"v4"`
				V6    string `json:"v6"`
				Ports []int  `json:"ports"`
			} `json:"endpoint"`
		} `json:"peers"`
		Interface struct {
			Addresses struct {
				V4 string `json:"v4"`
				V6 string `json:"v6"`
			} `json:"addresses"`
		} `json:"interface"`
	} `json:"config"`
}

func (d *apiDevice) fill(a *Account) error {
	if d.ID != "" {
		a.ID = d.ID
	}
	if d.Token != "" {
		a.Token = d.Token
	}
	if d.Account.AccountType != "" {
		a.AccountType = d.Account.AccountType
		a.License = d.Account.License
		a.WarpPlus = IsPlus(d.Account.AccountType, d.Account.PremiumData)
	}
	cfg := d.Config
	if cfg.ClientID != "" {
		a.ClientID = cfg.ClientID
	}
	if cfg.Interface.Addresses.V4 != "" {
		a.AddressV4 = cfg.Interface.Addresses.V4
	}
	if cfg.Interface.Addresses.V6 != "" {
		a.AddressV6 = cfg.Interface.Addresses.V6
	}
	if len(cfg.Peers) > 0 {
		p := cfg.Peers[0]
		host4, host6 := hostOnly(p.Endpoint.V4), hostOnly(p.Endpoint.V6)
		if strings.Contains(p.PublicKey, "BEGIN") {
			// The device is enrolled for MASQUE: the peer key is the
			// endpoint's ECDSA key (PEM) and the addresses are the MASQUE
			// edge's. The WireGuard fields keep their last values.
			if _, err := ParseECPublicKey(p.PublicKey); err != nil {
				return fmt.Errorf("bad MASQUE endpoint key from API: %w", err)
			}
			a.MasquePeerKey = p.PublicKey
			a.MasqueEndpoint, a.MasqueEndpointV6 = host4, host6
			a.Tunnel = TunnelMASQUE
		} else {
			if p.PublicKey != "" {
				k, err := ParseKey(p.PublicKey)
				if err != nil {
					return fmt.Errorf("bad peer key from API: %w", err)
				}
				a.PeerKey = k
			}
			if host4 != "" {
				a.Endpoint = net.JoinHostPort(host4, "2408")
			}
			if host6 != "" {
				a.EndpointV6 = net.JoinHostPort(host6, "2408")
			}
			a.Tunnel = ""
		}
	}
	if a.PeerKey.IsZero() {
		a.PeerKey, _ = ParseKey(DefaultPeerPublicKey)
	}
	if a.AddressV4 == "" {
		return errors.New("API response has no tunnel address")
	}
	return nil
}

// hostOnly strips the port (Cloudflare sends "162.159.192.7:0" and
// "[2606:4700:d0::a29f:c007]:0") and IPv6 brackets.
func hostOnly(s string) string {
	if s == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	return strings.Trim(s, "[]")
}

// --- calls --------------------------------------------------------------

func (c *Client) do(ctx context.Context, method, path, token string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+"/"+c.Version+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("CF-Client-Version", clientVersion)
	req.Header.Set("Connection", "Keep-Alive")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Status: resp.StatusCode, Body: string(data)}
	}
	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode API response: %w", err)
		}
	}
	return nil
}

// Register creates a new free WARP device + account.
func (c *Client) Register(ctx context.Context) (*Account, error) {
	priv, err := NewPrivateKey()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	req := map[string]any{
		"fcm_token":     "",
		"install_id":    "",
		"key":           priv.Public().String(),
		"locale":        "en_US",
		"model":         c.Model,
		"tos":           now.Format(time.RFC3339Nano),
		"serial_number": "",
		"os_version":    "16.0.0",
		"key_type":      "curve25519",
		"tunnel_type":   "wireguard",
	}
	var dev apiDevice
	if err := c.do(ctx, http.MethodPost, "/reg", "", req, &dev); err != nil {
		return nil, err
	}
	if dev.ID == "" || dev.Token == "" {
		return nil, errors.New("API registration response is missing id/token")
	}
	acc := &Account{PrivateKey: priv, Source: "registered", CreatedAt: now.UTC()}
	if err := dev.fill(acc); err != nil {
		return nil, err
	}
	return acc, nil
}

// Refresh re-reads the device config and account details from Cloudflare.
func (c *Client) Refresh(ctx context.Context, a *Account) error {
	if a.ID == "" || a.Token == "" {
		return errors.New("account has no API credentials (imported from a WireGuard file?)")
	}
	var dev apiDevice
	if err := c.do(ctx, http.MethodGet, "/reg/"+a.ID, a.Token, nil, &dev); err != nil {
		return err
	}
	if err := dev.fill(a); err != nil {
		return err
	}
	var acc apiAccount
	if err := c.do(ctx, http.MethodGet, "/reg/"+a.ID+"/account", a.Token, nil, &acc); err == nil && acc.AccountType != "" {
		a.AccountType = acc.AccountType
		a.License = acc.License
		a.WarpPlus = IsPlus(acc.AccountType, acc.PremiumData)
	}
	return nil
}

// ApplyLicense binds a WARP+ license key to the account and refreshes it.
func (c *Client) ApplyLicense(ctx context.Context, a *Account, license string) error {
	if a.ID == "" || a.Token == "" {
		return errors.New("account has no API credentials")
	}
	if err := c.do(ctx, http.MethodPut, "/reg/"+a.ID+"/account", a.Token, map[string]string{"license": license}, nil); err != nil {
		return err
	}
	return c.Refresh(ctx, a)
}

// Ping makes a read-only request (GET /client_config, no account needed)
// and returns how long it took: it tells whether the API is reachable.
func (c *Client) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	var out map[string]any
	err := c.do(ctx, http.MethodGet, "/client_config", "", nil, &out)
	return time.Since(start), err
}

// EnrollMASQUE gives the device a new ECDSA key for the MASQUE transport.
// Cloudflare keeps one key per device, so the WireGuard key stops working
// until EnrollWireGuard is called.
func (c *Client) EnrollMASQUE(ctx context.Context, a *Account) error {
	if !a.CanEnroll() {
		return errors.New("account has no API credentials (imported from a WireGuard file?); MASQUE needs a registered account")
	}
	_, encoded, pub, err := NewMasqueKey()
	if err != nil {
		return err
	}
	body := map[string]string{
		"key":         base64.StdEncoding.EncodeToString(pub),
		"key_type":    "secp256r1",
		"tunnel_type": "masque",
	}
	var dev apiDevice
	if err := c.do(ctx, http.MethodPatch, "/reg/"+a.ID, a.Token, body, &dev); err != nil {
		return err
	}
	upd := *a
	if err := dev.fill(&upd); err != nil {
		return err
	}
	if !upd.OnMASQUE() {
		return errors.New("API did not switch the device to MASQUE")
	}
	upd.MasqueKey = encoded
	*a = upd
	return nil
}

// EnrollWireGuard switches the device back to its WireGuard key.
func (c *Client) EnrollWireGuard(ctx context.Context, a *Account) error {
	if !a.CanEnroll() {
		return errors.New("account has no API credentials; it can only be used with MASQUE")
	}
	body := map[string]string{
		"key":         a.PrivateKey.Public().String(),
		"key_type":    "curve25519",
		"tunnel_type": "wireguard",
	}
	var dev apiDevice
	if err := c.do(ctx, http.MethodPatch, "/reg/"+a.ID, a.Token, body, &dev); err != nil {
		return err
	}
	upd := *a
	if err := dev.fill(&upd); err != nil {
		return err
	}
	if upd.OnMASQUE() {
		return errors.New("API did not switch the device to WireGuard")
	}
	*a = upd
	return nil
}

// Delete removes the device registration from Cloudflare.
func (c *Client) Delete(ctx context.Context, a *Account) error {
	if a.ID == "" || a.Token == "" {
		return nil
	}
	return c.do(ctx, http.MethodDelete, "/reg/"+a.ID, a.Token, nil, nil)
}
