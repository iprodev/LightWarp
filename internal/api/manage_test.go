package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iprodev/LightWarp/internal/doctor"
	"github.com/iprodev/LightWarp/internal/logbuf"
)

type fakeManager struct {
	accounts  []Account
	gotN      int
	gotLic    string
	imported  string
	patched   map[string]any
	saved     string
	removed   string
	unreg     bool
	restarts  int
	noRestart bool
}

func (f *fakeManager) Info() Info {
	return Info{Version: "v9", ConfigPath: "/x.yaml", ConfigWritable: true}
}
func (f *fakeManager) Accounts() []Account { return f.accounts }
func (f *fakeManager) Register(_ context.Context, n int, lic string) ([]Account, error) {
	f.gotN, f.gotLic = n, lic
	if n == 3 {
		return []Account{{Index: 2}}, errors.New("rate limited after 1")
	}
	return []Account{{Index: 2, ID: "newacct1"}}, nil
}
func (f *fakeManager) Import(_ context.Context, data []byte) (ImportResult, error) {
	if string(data) == "garbage" {
		return ImportResult{}, BadRequest(errors.New("unrecognised file format"))
	}
	f.imported = string(data)
	return ImportResult{Added: []Account{{Index: 3}}}, nil
}
func (f *fakeManager) License(_ context.Context, ref, key string) (Account, error) {
	if ref == "nope" {
		return Account{}, BadRequest(errors.New("no account matches"))
	}
	return Account{ID: ref, WarpPlus: key != ""}, nil
}
func (f *fakeManager) RemoveAccount(_ context.Context, ref string, unregister bool) error {
	f.removed, f.unreg = ref, unregister
	return nil
}
func (f *fakeManager) Config() (ConfigFile, error) {
	return ConfigFile{Path: "/x.yaml", Writable: true, YAML: "count: 2\n"}, nil
}
func (f *fakeManager) SaveConfig(b []byte) (ReloadResult, error) {
	f.saved = string(b)
	return ReloadResult{Changed: []string{"count"}}, nil
}
func (f *fakeManager) PatchConfig(v map[string]any) (ReloadResult, error) {
	if v["count"] == float64(0) {
		return ReloadResult{}, BadRequest(errors.New("count must be between 1 and 1000"))
	}
	f.patched = v
	return ReloadResult{Changed: []string{"auth"}, Restart: []string{"listen"}}, nil
}
func (f *fakeManager) Doctor(context.Context) []doctor.Result {
	return []doctor.Result{{Check: "clock", Level: doctor.OK, Detail: "fine"}}
}
func (f *fakeManager) Logs(after uint64, limit int) []logbuf.Entry {
	if after > 0 {
		return nil
	}
	return []logbuf.Entry{{Seq: 1, Msg: "hello"}}
}
func (f *fakeManager) Restart() error {
	if f.noRestart {
		return ErrNotSupported
	}
	f.restarts++
	return nil
}

func call(t *testing.T, method, url, token, body string) (int, map[string]any, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return resp.StatusCode, m, string(b)
}

func TestManagerEndpoints(t *testing.T) {
	m := &fakeManager{}
	base := start(t, &Server{Pool: &fakeBackend{st: exposedStatus()}, Token: "t", Manage: m})

	if code, _, _ := call(t, "GET", base+"/api/accounts", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("accounts without token: %d", code)
	}
	if code, _, body := call(t, "GET", base+"/api/accounts", "t", ""); code != 200 || strings.TrimSpace(body) != "[]" {
		t.Fatalf("empty accounts must be [], got %d %q", code, body)
	}
	if code, info, _ := call(t, "GET", base+"/api/info", "t", ""); code != 200 || info["version"] != "v9" || info["config_writable"] != true {
		t.Fatalf("info: %d %v", code, info)
	}

	code, res, _ := call(t, "POST", base+"/api/accounts", "t", `{"count":2,"license":"KEY"}`)
	if code != 200 || m.gotN != 2 || m.gotLic != "KEY" || len(res["added"].([]any)) != 1 {
		t.Fatalf("register: %d %v n=%d", code, res, m.gotN)
	}
	if code, _, _ := call(t, "POST", base+"/api/accounts", "t", `{"count":51}`); code != 400 {
		t.Fatalf("too many: %d", code)
	}
	code, res, _ = call(t, "POST", base+"/api/accounts", "t", `{"count":3}`)
	if code != 200 || res["error"] == nil || len(res["added"].([]any)) != 1 {
		t.Fatalf("partial registration must report what was added and why it stopped: %d %v", code, res)
	}
	if code, _, _ := call(t, "POST", base+"/api/accounts", "t", `{bad`); code != 400 {
		t.Fatalf("bad JSON: %d", code)
	}

	if code, _, _ := call(t, "POST", base+"/api/accounts/import", "t", "[Interface]\nPrivateKey = x\n"); code != 200 || !strings.HasPrefix(m.imported, "[Interface]") {
		t.Fatalf("import: %d %q", code, m.imported)
	}
	if code, _, _ := call(t, "POST", base+"/api/accounts/import", "t", "garbage"); code != 400 {
		t.Fatalf("bad import: %d", code)
	}
	if code, _, _ := call(t, "POST", base+"/api/accounts/import", "t", strings.Repeat("x", maxImportBytes+1)); code != 400 {
		t.Fatalf("huge import: %d", code)
	}

	if code, acc, _ := call(t, "POST", base+"/api/accounts/abcd1234/license", "t", `{"key":"K-1"}`); code != 200 || acc["warp_plus"] != true {
		t.Fatalf("license: %d %v", code, acc)
	}
	if code, _, _ := call(t, "POST", base+"/api/accounts/abcd1234/license", "t", `{}`); code != 400 {
		t.Fatalf("empty key: %d", code)
	}
	if code, _, _ := call(t, "POST", base+"/api/accounts/nope/license", "t", `{"key":"K"}`); code != 400 {
		t.Fatalf("unknown account: %d", code)
	}
	if code, _, _ := call(t, "DELETE", base+"/api/accounts/abcd1234?unregister=1", "t", ""); code != 200 || m.removed != "abcd1234" || !m.unreg {
		t.Fatalf("remove: %d %q %v", code, m.removed, m.unreg)
	}

	if code, c, _ := call(t, "GET", base+"/api/config", "t", ""); code != 200 || c["yaml"] != "count: 2\n" || c["writable"] != true {
		t.Fatalf("config: %d %v", code, c)
	}
	if code, r, _ := call(t, "PATCH", base+"/api/config", "t", `{"auth.username":"bob"}`); code != 200 || m.patched["auth.username"] != "bob" ||
		r["restart_required"].([]any)[0] != "listen" {
		t.Fatalf("patch: %d %v", code, r)
	}
	if code, r, _ := call(t, "PATCH", base+"/api/config", "t", `{"count":0}`); code != 400 || !strings.Contains(r["error"].(string), "count") {
		t.Fatalf("invalid patch: %d %v", code, r)
	}
	if code, _, _ := call(t, "PUT", base+"/api/config", "t", "count: 4\n"); code != 200 || m.saved != "count: 4\n" {
		t.Fatalf("put: %d %q", code, m.saved)
	}

	if code, _, body := call(t, "GET", base+"/api/doctor", "t", ""); code != 200 || !strings.Contains(body, `"level": "ok"`) {
		t.Fatalf("doctor: %d %s", code, body)
	}
	if code, _, body := call(t, "GET", base+"/api/logs", "t", ""); code != 200 || !strings.Contains(body, "hello") {
		t.Fatalf("logs: %d %s", code, body)
	}
	if _, _, body := call(t, "GET", base+"/api/logs?after=1", "t", ""); strings.TrimSpace(body) != "[]" {
		t.Fatalf("no new logs must be [], got %q", body)
	}
	if code, _, _ := call(t, "POST", base+"/api/restart", "t", ""); code != http.StatusAccepted || m.restarts != 1 {
		t.Fatalf("restart: %d %d", code, m.restarts)
	}
	m.noRestart = true
	if code, _, _ := call(t, "POST", base+"/api/restart", "t", ""); code != http.StatusNotImplemented {
		t.Fatalf("restart not supported: %d", code)
	}
}

// Without a Manager the full-control endpoints do not exist.
func TestManagerOptional(t *testing.T) {
	base := start(t, &Server{Pool: &fakeBackend{st: exposedStatus()}})
	if code, _, _ := call(t, "GET", base+"/api/accounts", "", ""); code != http.StatusNotFound {
		t.Fatalf("accounts without a manager: %d", code)
	}
}

func TestTLSCertificate(t *testing.T) {
	dir := t.TempDir()
	c1, err := LoadOrCreateCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := LoadOrCreateCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp := Fingerprint(c1.Certificate[0])
	if fp != Fingerprint(c2.Certificate[0]) || len(fp) != 64 {
		t.Fatalf("certificate must be created once and reused: %s", fp)
	}
	if got, err := CertFingerprint(dir); err != nil || got != fp {
		t.Fatalf("CertFingerprint = %q, %v; want %q", got, err, fp)
	}
	if st, err := os.Stat(filepath.Join(dir, KeyFile)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode: %v %v", st.Mode(), err)
	}

	// The server speaks HTTPS with that certificate.
	srv := &Server{Pool: &fakeBackend{st: exposedStatus()}, TLS: &c1}
	base := strings.Replace(start(t, srv), "http://", "https://", 1)
	var seen string
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error { seen = Fingerprint(cs.PeerCertificates[0].Raw); return nil }}}}
	resp, err := hc.Get(base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if seen != fp {
		t.Fatalf("served certificate %s, want %s", seen, fp)
	}
	if _, err := http.Get(strings.Replace(base, "https://", "http://", 1) + "/healthz"); err == nil {
		// Plain HTTP to a TLS port fails at the protocol level; a 400
		// "client sent an HTTP request to an HTTPS server" is fine too.
		t.Log("plain HTTP answered (Go's TLS server replies with 400)")
	}
}
