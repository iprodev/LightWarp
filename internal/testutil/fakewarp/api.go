package fakewarp

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/iprodev/LightWarp/internal/warp"
)

// API is a stand-in for the WARP registration API. Devices it registers are
// added as peers of the WireGuard edge, and keys enrolled for MASQUE are let
// into the MASQUE edge, so the accounts it hands out really work. Either
// edge may be nil.
type API struct {
	URL string
	// Registrations counts POST /reg calls that created a device;
	// Enrollments counts key changes (PATCH /reg/{id}).
	Registrations atomic.Int32
	Enrollments   atomic.Int32
	// RateLimit > 0 answers HTTP 429 once that many devices exist.
	RateLimit atomic.Int32

	wg  *Server
	mq  *MasqueServer
	ln  net.Listener
	srv *http.Server

	mu      sync.Mutex
	devices map[string]*apiDevice
	n       int
}

type apiDevice struct {
	id, token string
	wgKey     warp.Key // public
	ec        *ecdsa.PublicKey
	masque    bool
	ip        string
	plus      bool
}

// StartAPI serves the API on a local port. Point warp.BaseURL at a.URL.
func StartAPI(wgEdge *Server, mq *MasqueServer) (*API, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	a := &API{wg: wgEdge, mq: mq, ln: ln, devices: map[string]*apiDevice{}, URL: "http://" + ln.Addr().String()}
	mux := http.NewServeMux()
	v := "/" + warp.DefaultAPIVersion
	mux.HandleFunc("POST "+v+"/reg", a.register)
	mux.HandleFunc("GET "+v+"/client_config", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"captive_portal":[],"denylist":[]}`))
	})
	mux.HandleFunc("GET "+v+"/reg/{id}", a.auth(func(w http.ResponseWriter, _ *http.Request, d *apiDevice) { a.writeDevice(w, d) }))
	mux.HandleFunc("PATCH "+v+"/reg/{id}", a.auth(a.patch))
	mux.HandleFunc("DELETE "+v+"/reg/{id}", a.auth(a.remove))
	mux.HandleFunc("GET "+v+"/reg/{id}/account", a.auth(func(w http.ResponseWriter, _ *http.Request, d *apiDevice) {
		json.NewEncoder(w).Encode(accountJSON(d))
	}))
	mux.HandleFunc("PUT "+v+"/reg/{id}/account", a.auth(func(w http.ResponseWriter, _ *http.Request, d *apiDevice) {
		a.mu.Lock()
		d.plus = true
		a.mu.Unlock()
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
	}))
	a.srv = &http.Server{Handler: mux}
	go a.srv.Serve(ln)
	return a, nil
}

// Close stops the API.
func (a *API) Close() { a.srv.Close() }

// Devices is the number of registered devices.
func (a *API) Devices() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.devices)
}

func (a *API) auth(h func(http.ResponseWriter, *http.Request, *apiDevice)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		d := a.devices[r.PathValue("id")]
		a.mu.Unlock()
		if d == nil || r.Header.Get("Authorization") != "Bearer "+d.token {
			http.Error(w, `{"errors":[{"message":"unauthorized"}]}`, http.StatusUnauthorized)
			return
		}
		h(w, r, d)
	}
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key     string `json:"key"`
		KeyType string `json:"key_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Key == "" {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if lim := a.RateLimit.Load(); lim > 0 && a.Registrations.Load() >= lim {
		http.Error(w, `{"errors":[{"code":1015}]}`, http.StatusTooManyRequests)
		return
	}
	pub, err := warp.ParseKey(body.Key)
	if err != nil {
		http.Error(w, "bad key", http.StatusBadRequest)
		return
	}
	ip, err := a.allocIP(pub)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.mu.Lock()
	a.n++
	d := &apiDevice{id: fmt.Sprintf("dev-%04d", a.n), token: fmt.Sprintf("tok-%04d", a.n), wgKey: pub, ip: ip}
	a.devices[d.id] = d
	a.mu.Unlock()
	a.Registrations.Add(1)
	a.writeDevice(w, d)
}

func (a *API) allocIP(pub warp.Key) (string, error) {
	if a.wg != nil {
		return a.wg.AddPeer(pub)
	}
	if a.mq != nil {
		return a.mq.nextIP().String(), nil
	}
	return "10.97.0.2", nil
}

// patch switches the device key between WireGuard and MASQUE.
func (a *API) patch(w http.ResponseWriter, r *http.Request, d *apiDevice) {
	var body struct {
		Key        string `json:"key"`
		KeyType    string `json:"key_type"`
		TunnelType string `json:"tunnel_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	ip := netip.MustParseAddr(d.ip)
	switch {
	case body.KeyType == "secp256r1" && body.TunnelType == "masque":
		der, err := base64.StdEncoding.DecodeString(body.Key)
		if err != nil {
			http.Error(w, "bad key", http.StatusBadRequest)
			return
		}
		pub, err := x509.ParsePKIXPublicKey(der)
		ec, ok := pub.(*ecdsa.PublicKey)
		if err != nil || !ok {
			http.Error(w, "bad key", http.StatusBadRequest)
			return
		}
		if a.mq != nil {
			a.mq.Unenroll(ip)
			a.mq.Enroll(ec, ip)
		}
		if a.wg != nil {
			_ = a.wg.RemovePeer(d.wgKey) // one key per device, as at Cloudflare
		}
		a.mu.Lock()
		d.ec, d.masque = ec, true
		a.mu.Unlock()
	case body.KeyType == "curve25519":
		pub, err := warp.ParseKey(body.Key)
		if err != nil {
			http.Error(w, "bad key", http.StatusBadRequest)
			return
		}
		if a.wg != nil {
			_ = a.wg.SetPeer(pub, d.ip)
		}
		if a.mq != nil {
			a.mq.Unenroll(ip)
		}
		a.mu.Lock()
		d.wgKey, d.ec, d.masque = pub, nil, false
		a.mu.Unlock()
	default:
		http.Error(w, "unsupported key type", http.StatusBadRequest)
		return
	}
	a.Enrollments.Add(1)
	a.writeDevice(w, d)
}

func (a *API) remove(w http.ResponseWriter, _ *http.Request, d *apiDevice) {
	a.mu.Lock()
	delete(a.devices, d.id)
	a.mu.Unlock()
	if a.wg != nil {
		_ = a.wg.RemovePeer(d.wgKey)
	}
	if a.mq != nil {
		a.mq.Unenroll(netip.MustParseAddr(d.ip))
	}
	w.WriteHeader(http.StatusNoContent)
}

func accountJSON(d *apiDevice) map[string]any {
	typ := "free"
	if d.plus {
		typ = "limited"
	}
	// Like Cloudflare, warp_plus is true even for free accounts.
	return map[string]any{"id": "acc-" + d.id, "account_type": typ, "warp_plus": true, "premium_data": 0, "license": "LICENSE-" + d.id}
}

func (a *API) writeDevice(w http.ResponseWriter, d *apiDevice) {
	a.mu.Lock()
	defer a.mu.Unlock()
	peer := map[string]any{}
	if d.masque && a.mq != nil {
		peer["public_key"] = a.mq.KeyPEM
		peer["endpoint"] = map[string]any{"v4": "127.0.0.1:0", "v6": "[::1]:0"}
	} else {
		key := ""
		if a.wg != nil {
			key = a.wg.Key.Public().String()
		} else {
			key = warp.DefaultPeerPublicKey
		}
		peer["public_key"] = key
		peer["endpoint"] = map[string]any{"v4": "127.0.0.1:0", "v6": "[::1]:0", "host": "engage.cloudflareclient.com:2408"}
	}
	tunnel := "wireguard"
	if d.masque {
		tunnel = "masque"
	}
	resp := map[string]any{
		"id": d.id, "token": d.token, "type": "a", "model": "PC", "tunnel_type": tunnel,
		"account": accountJSON(d),
		"config": map[string]any{
			"client_id": base64.StdEncoding.EncodeToString([]byte{1, 2, 3}),
			"peers":     []any{peer},
			"interface": map[string]any{"addresses": map[string]any{"v4": d.ip, "v6": "fd00::" + strings.ReplaceAll(d.ip, ".", ":")}},
		},
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
