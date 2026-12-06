package warp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const regResponse = `{
  "id": "6f2a1b3c-0000-4000-8000-1234567890ab",
  "type": "a",
  "model": "PC",
  "key": "%KEY%",
  "account": {"id": "acc-1", "account_type": "free", "warp_plus": true, "premium_data": 0, "license": "AAAA-BBBB-CCCC"},
  "token": "tok-123",
  "warp_enabled": false,
  "key_type": "curve25519",
  "tunnel_type": "wireguard",
  "config": {
    "client_id": "q83v",
    "peers": [{"public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
      "endpoint": {"v4": "162.159.192.7:0", "v6": "[2606:4700:d0::a29f:c007]:0", "host": "engage.cloudflareclient.com:2408", "ports": [2408, 500]}}],
    "interface": {"addresses": {"v4": "172.16.0.2", "v6": "2606:4700:110:8a36::1"}},
    "services": {"http_proxy": "172.16.0.1:2480"}
  }
}`

func mockAPI(t *testing.T) (*Client, *atomic.Int32) {
	var regs atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("CF-Client-Version") == "" || !strings.HasPrefix(r.UserAgent(), "1.1.1.1/") {
			http.Error(w, "bad client", http.StatusForbidden)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/"+DefaultAPIVersion+"/reg":
			if regs.Add(1) > 2 {
				http.Error(w, `{"errors":[{"code":1015}]}`, http.StatusTooManyRequests)
				return
			}
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			if body["tos"] == "" || body["key"] == "" || body["install_id"] == nil {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			w.Write([]byte(strings.Replace(regResponse, "%KEY%", body["key"].(string), 1)))
		case r.Header.Get("Authorization") != "Bearer tok-123":
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/account"):
			w.Write([]byte(`{"id":"acc-1","account_type":"limited","warp_plus":true,"license":"PLUS-KEY"}`))
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/account"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet:
			w.Write([]byte(strings.Replace(regResponse, "%KEY%", "x", 1)))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient(nil)
	c.BaseURL = srv.URL
	return c, &regs
}

func TestRegisterLicenseDelete(t *testing.T) {
	c, _ := mockAPI(t)
	ctx := context.Background()
	a, err := c.Register(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == "" || a.Token != "tok-123" || a.AddressV4 != "172.16.0.2" || a.AddressV6 == "" {
		t.Fatalf("bad account %+v", a)
	}
	if a.Endpoint != "162.159.192.7:2408" {
		t.Fatalf("endpoint %q", a.Endpoint)
	}
	r, ok := a.Reserved()
	if !ok || r != [3]byte{0xab, 0xcd, 0xef} {
		t.Fatalf("reserved %v %v", r, ok)
	}
	if a.PeerKey.String() != DefaultPeerPublicKey || a.WarpPlus || !a.CanReplace() {
		t.Fatalf("unexpected %+v", a)
	}
	if err := c.ApplyLicense(ctx, a, "PLUS-KEY"); err != nil {
		t.Fatal(err)
	}
	if !a.WarpPlus || a.AccountType != "limited" || a.CanReplace() {
		t.Fatalf("license not reflected: %+v", a)
	}
	if err := c.Delete(ctx, a); err != nil {
		t.Fatal(err)
	}
}

func TestRateLimit(t *testing.T) {
	c, _ := mockAPI(t)
	for i := 0; i < 2; i++ {
		if _, err := c.Register(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Register(context.Background()); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
}

func TestParseWireGuardConf(t *testing.T) {
	conf := `[Interface]
PrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=
Address = 172.16.0.2/32, 2606:4700:110:8a36::1/128 # comment
DNS = 1.1.1.1
MTU = 1280

[Peer]
PublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = engage.cloudflareclient.com:2408
Reserved = 171, 205, 239
`
	a, err := ParseWireGuardConf([]byte(conf))
	if err != nil {
		t.Fatal(err)
	}
	if a.AddressV4 != "172.16.0.2" || a.AddressV6 != "2606:4700:110:8a36::1" || a.Endpoint != "engage.cloudflareclient.com:2408" {
		t.Fatalf("%+v", a)
	}
	if r, ok := a.Reserved(); !ok || r != [3]byte{171, 205, 239} {
		t.Fatalf("reserved %v", r)
	}
	if a.CanReplace() {
		t.Fatal("imported accounts must never be replaced automatically")
	}
	addrs, err := a.Addresses()
	if err != nil || len(addrs) != 2 {
		t.Fatalf("%v %v", addrs, err)
	}
}

func TestImportWgcfAccountAndStore(t *testing.T) {
	c, _ := mockAPI(t)
	dir := t.TempDir()
	toml := filepath.Join(dir, "wgcf-account.toml")
	os.WriteFile(toml, []byte("access_token = 'tok-123'\ndevice_id = 'dev-9'\nlicense_key = 'L'\nprivate_key = 'yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk='\n"), 0o600)
	accs, err := ImportFile(context.Background(), toml, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(accs) != 1 || accs[0].AddressV4 != "172.16.0.2" || !accs[0].WarpPlus {
		t.Fatalf("%+v", accs[0])
	}

	s, err := OpenStore(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := c.Register(context.Background())
	if err := s.Add(accs[0], a2); err != nil {
		t.Fatal(err)
	}
	s2, err := OpenStore(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.All()) != 2 || s2.All()[1].PrivateKey != a2.PrivateKey {
		t.Fatal("store did not round-trip")
	}
	if fi, _ := os.Stat(s2.Path()); fi.Mode().Perm() != 0o600 {
		t.Fatalf("store permissions %v", fi.Mode().Perm())
	}
	found, idx, err := s2.Find("2")
	if err != nil || idx != 2 || found.PrivateKey != a2.PrivateKey {
		t.Fatalf("find: %v %d", err, idx)
	}
	// Replace keeps the position.
	a3, _ := NewPrivateKey()
	repl := &Account{PrivateKey: a3, AddressV4: "172.16.0.9", Source: "registered"}
	if err := s2.Replace(accs[0], repl); err != nil {
		t.Fatal(err)
	}
	if s2.All()[0] != repl || len(s2.All()) != 2 {
		t.Fatal("replace did not keep the slot order")
	}
	// Without a device ID an account goes by the ID Short shows.
	if found, idx, err := s2.Find(repl.Short()); err != nil || idx != 1 || found != repl {
		t.Fatalf("find %s: %v %d", repl.Short(), err, idx)
	}
	if found, _, err := s2.Find(a2.Short()); err != nil || found.PrivateKey != a2.PrivateKey {
		t.Fatalf("find %s: %v", a2.Short(), err)
	}
}
