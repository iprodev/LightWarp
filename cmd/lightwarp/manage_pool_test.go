package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/logbuf"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

// The app's endpoints against a real pool, a fake WARP edge and a fake WARP
// API: accounts, settings with reload, logs and restart.
func TestManagerWithPool(t *testing.T) {
	edge, err := fakewarp.Start(1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(edge.Close)
	fapi, err := fakewarp.StartAPI(edge, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fapi.Close)
	oldURL := warp.BaseURL
	warp.BaseURL = fapi.URL
	t.Cleanup(func() { warp.BaseURL = oldURL })

	dir := t.TempDir()
	store, err := warp.OpenStore(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Add(edge.Accounts...); err != nil {
		t.Fatal(err)
	}
	socks := freePort(t)
	path := filepath.Join(dir, "config.yaml")
	file := fmt.Sprintf(`# test config
data_dir: %s
count: 1                  # tunnels
socks_base_port: %d

pool:
  socks: ""
  http: ""
auth:
  username: ""            # proxy user
  password: ""
warp:
  auto_register: false
  register_delay: 10ms
tunnel:
  endpoints: [%q]
health:
  url: %s
`, filepath.Join(dir, "data"), socks, edge.Endpoint(), edge.TraceURL())
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	logs := logbuf.New(100)
	log := slog.New(logs.Handler(slog.NewTextHandler(io.Discard, nil)))
	ep := netip.MustParseAddrPort(edge.Endpoint())
	p, err := pool.New(cfg, store, []netip.AddrPort{ep}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)

	restarts := 0
	m := &manager{
		pool: p, store: store, path: path, logs: logs, started: time.Now(),
		load:    config.Parse,
		restart: func() error { restarts++; return nil },
		reload: func() (api.ReloadResult, error) {
			next, err := config.Load(path)
			if err != nil {
				return api.ReloadResult{}, err
			}
			changed, restart, err := p.Reload(next)
			return api.ReloadResult{Changed: changed, Restart: restart}, err
		},
	}
	srv := &api.Server{Pool: p, Manage: m, Log: log}
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	if err := srv.Start(addr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	base := "http://" + addr

	req := func(method, path, body string, out any) int {
		t.Helper()
		r, _ := http.NewRequest(method, base+path, strings.NewReader(body))
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if out != nil {
			if err := json.Unmarshal(b, out); err != nil {
				t.Fatalf("%s %s: %v: %s", method, path, err, b)
			}
		}
		return resp.StatusCode
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %s", what)
			}
		}
	}
	waitFor("tunnel healthy", func() bool { return p.Status().Healthy == 1 })

	var info api.Info
	if req("GET", "/api/info", "", &info); info.ConfigPath != path || !info.ConfigWritable || !info.CanRestart {
		t.Fatalf("info %+v", info)
	}

	var accs []api.Account
	if req("GET", "/api/accounts", "", &accs); len(accs) != 1 || accs[0].Slot != 1 || accs[0].State != "ok" {
		t.Fatalf("accounts %+v", accs)
	}

	var reg struct {
		Added []api.Account
		Error string
	}
	if code := req("POST", "/api/accounts", `{"count":2}`, &reg); code != 200 || len(reg.Added) != 2 || reg.Error != "" {
		t.Fatalf("register: %d %+v", code, reg)
	}
	if n := len(store.All()); n != 3 || fapi.Devices() != 2 {
		t.Fatalf("store has %d accounts, API %d devices", n, fapi.Devices())
	}

	var lic api.Account
	if code := req("POST", "/api/accounts/"+reg.Added[0].ID+"/license", `{"key":"AAAA-BBBB-CCCC"}`, &lic); code != 200 || lic.Type != "limited" {
		t.Fatalf("license: %d %+v", code, lic)
	}

	key, _ := warp.NewPrivateKey()
	conf := fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = 172.16.0.77/32\n[Peer]\nPublicKey = %s\nEndpoint = %s\n",
		key, warp.DefaultPeerPublicKey, edge.Endpoint())
	var imp api.ImportResult
	if code := req("POST", "/api/accounts/import", conf, &imp); code != 200 || len(imp.Added) != 1 || imp.Added[0].IPv4 != "172.16.0.77" {
		t.Fatalf("import: %d %+v", code, imp)
	}
	if code := req("POST", "/api/accounts/import", "hello", nil); code != 400 {
		t.Fatalf("bad import: %d", code)
	}

	if code := req("DELETE", "/api/accounts/"+reg.Added[1].ID+"?unregister=true", "", nil); code != 200 {
		t.Fatalf("remove: %d", code)
	}
	if n := len(store.All()); n != 3 || fapi.Devices() != 1 {
		t.Fatalf("after remove: %d accounts, %d devices", n, fapi.Devices())
	}

	// Settings: a password applies at once and the file keeps its layout.
	var res api.ReloadResult
	if code := req("PATCH", "/api/config", `{"auth.username":"alice","auth.password":"s3cret","count":2}`, &res); code != 200 {
		t.Fatalf("patch: %d", code)
	}
	if !strings.Contains(strings.Join(res.Changed, ","), "auth") || strings.Join(res.Restart, ",") != "count" {
		t.Fatalf("reload result %+v", res)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "count: 2                  # tunnels\nsocks_base_port") ||
		!strings.Contains(string(b), "  username: alice         # proxy user") || !strings.Contains(string(b), "\n\npool:") {
		t.Fatalf("file layout changed:\n%s", b)
	}
	if p.Config().Auth.Username != "alice" {
		t.Fatal("new password not applied")
	}
	var e map[string]string
	if code := req("PATCH", "/api/config", `{"listen":"0.0.0.0","auth.username":"","auth.password":""}`, &e); code != 400 || !strings.Contains(e["error"], "auth") {
		t.Fatalf("open proxy must be refused: %d %v", code, e)
	}
	if b2, _ := os.ReadFile(path); string(b2) != string(b) {
		t.Fatal("refused change was written")
	}
	if code := req("PUT", "/api/config", "count: 0\n", &e); code != 400 {
		t.Fatalf("invalid file: %d", code)
	}

	var c api.ConfigFile
	if req("GET", "/api/config", "", &c); c.YAML != string(b) || !c.Writable {
		t.Fatalf("config %+v", c)
	}
	auth, _ := c.Values["auth"].(map[string]any)
	proxy, _ := c.Values["proxy"].(map[string]any)
	if c.Values["count"] != float64(2) || auth["username"] != "alice" || proxy["idle_timeout"] != "10m0s" {
		t.Fatalf("values %v", c.Values)
	}

	var lines []logbuf.Entry
	if req("GET", "/api/logs", "", &lines); len(lines) == 0 {
		t.Fatal("no log lines")
	}

	if code := req("POST", "/api/restart", "", nil); code != http.StatusAccepted || restarts != 1 {
		t.Fatalf("restart: %d %d", code, restarts)
	}
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}
