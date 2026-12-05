package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
)

func TestPatchYAMLKeepsComments(t *testing.T) {
	in := `# LightWarp
count: 4                 # tunnels
listen: 127.0.0.1

auth:
  username: ""   # proxy user
  password: ""
tunnel:
  transport: wireguard
  endpoints: []           # pin endpoints
`
	out, err := patchYAML([]byte(in), map[string]any{
		"count":             float64(8), // JSON numbers arrive as float64
		"auth.username":     "bob",
		"auth.password":     "pw",
		"tunnel.endpoints":  []any{"162.159.192.1:2408", "188.114.97.3:4500"},
		"unique_ip.enabled": true, // a section that is not in the file yet
		"listen":            nil,  // back to the default
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		"# LightWarp", "count: 8 # tunnels", "username: bob # proxy user", "password: pw",
		"endpoints: ['162.159.192.1:2408', '188.114.97.3:4500'] # pin endpoints", "unique_ip:\n  enabled: true", "transport: wireguard",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "listen:") || strings.Contains(s, "8.0") {
		t.Errorf("listen not removed or number written as float:\n%s", s)
	}
	cfg, err := config.Parse(out)
	if err != nil {
		t.Fatalf("patched file does not load: %v\n%s", err, s)
	}
	if cfg.Count != 8 || cfg.Auth.Username != "bob" || len(cfg.Tunnel.Endpoints) != 2 || !cfg.UniqueIP.Enabled || cfg.Listen != "127.0.0.1" {
		t.Fatalf("values: %+v", cfg)
	}
}

// When every key exists, only the values change: blank lines and the
// column of each comment stay.
func TestPatchYAMLInPlace(t *testing.T) {
	in := "# LightWarp\n\ncount: 4                  # tunnels\nlisten: 127.0.0.1         # IP\n\nauth:\n  username: \"\"   # user\n  password: 'x'\ntunnel:\n  endpoints: []           # pin\n  noise: {count: 0}\n"
	out, err := patchYAML([]byte(in), map[string]any{
		"count": float64(12), "listen": "0.0.0.0", "auth.username": "a #b", "auth.password": "it's",
		"tunnel.endpoints": []any{"1.2.3.4:2408"}, "tunnel.noise": map[string]any{"count": float64(5)},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "# LightWarp\n\ncount: 12                 # tunnels\nlisten: 0.0.0.0           # IP\n\nauth:\n  username: 'a #b' # user\n  password: it's\ntunnel:\n  endpoints: ['1.2.3.4:2408'] # pin\n  noise: {count: 5}\n"
	if string(out) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	cfg, err := config.Parse(out)
	if err != nil || cfg.Auth.Username != "a #b" || cfg.Auth.Password != "it's" || cfg.Tunnel.Noise.Count != 5 || cfg.Count != 12 {
		t.Fatalf("parsed %+v %v", cfg, err)
	}
}

func TestPatchYAMLEmptyFileAndErrors(t *testing.T) {
	out, err := patchYAML(nil, map[string]any{"api.tls": true})
	if err != nil || strings.TrimSpace(string(out)) != "api:\n  tls: true" {
		t.Fatalf("empty file: %q %v", out, err)
	}
	if _, err := patchYAML([]byte("count: 4\n"), map[string]any{"count.x": 1}); err == nil {
		t.Fatal("setting a child of a scalar must fail")
	}
	if _, err := patchYAML([]byte("count: 4\n"), map[string]any{"a..b": 1}); err == nil {
		t.Fatal("empty key part must fail")
	}
}

func TestWriteConfigKeepsMode(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte("count: 1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := writeConfig(p, []byte("count: 2\n")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	st, _ := os.Stat(p)
	if string(b) != "count: 2\n" || st.Mode().Perm() != 0o640 {
		t.Fatalf("content %q mode %v", b, st.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Fatalf("temporary file left behind: %v", entries)
	}
}

func TestConfigValue(t *testing.T) {
	cfg, err := config.Parse([]byte("api:\n  token: abc\n  tls: true\ncount: 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"api.token": "abc", "api.tls": "true", "count": "3", "auth.username": ""} {
		if got, err := configValue(cfg, key); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", key, got, err, want)
		}
	}
	if _, err := configValue(cfg, "api.nope"); err == nil {
		t.Error("unknown key must fail")
	}
}

func TestAppLink(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.Parse([]byte("data_dir: " + dir + "\napi:\n  listen: 0.0.0.0:9090\n  token: tok\n  tls: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := appLink(cfg, "203.0.113.5"); err == nil {
		t.Fatal("TLS link without a certificate (and nothing running) must fail")
	}
	cert, err := loadCertForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	link, local, err := appLink(cfg, "203.0.113.5")
	if err != nil || local {
		t.Fatalf("link: %v local=%v", err, local)
	}
	if !strings.HasPrefix(link, "lightwarp://203.0.113.5:9090?") || !strings.Contains(link, "token=tok") ||
		!strings.Contains(link, "tls=1") || !strings.Contains(link, "fp="+cert) {
		t.Fatalf("link %s", link)
	}
	cfg.API.Listen, cfg.API.TLS = "127.0.0.1:9090", false
	link, local, err = appLink(cfg, "")
	if err != nil || !local || !strings.HasPrefix(link, "lightwarp://127.0.0.1:9090?") || strings.Contains(link, "fp=") {
		t.Fatalf("local link %s %v %v", link, local, err)
	}
}

func loadCertForTest(dir string) (string, error) {
	c, err := api.LoadOrCreateCert(dir)
	if err != nil {
		return "", err
	}
	return api.Fingerprint(c.Certificate[0]), nil
}

func TestConfigKind(t *testing.T) {
	for key, want := range map[string]reflect.Kind{
		"api.token": reflect.String, "auth.password": reflect.String, "count": reflect.Int,
		"api.tls": reflect.Bool, "tunnel.endpoints": reflect.Slice, "nope": reflect.Invalid, "count.x": reflect.Invalid,
	} {
		if got := configKind(key); got != want {
			t.Errorf("%s: %v, want %v", key, got, want)
		}
	}
}

// config set keeps a numeric password a string and parses other values.
func TestConfigSet(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte("count: 1   # n\nauth:\n  username: \"\"\n  password: \"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmdConfigSet([]string{"-c", p, "count=3", "auth.username=007", "auth.password=123456", "api.tls=true"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Count != 3 || cfg.Auth.Username != "007" || cfg.Auth.Password != "123456" || !cfg.API.TLS {
		t.Fatalf("%+v", cfg)
	}
	if err := cmdConfigSet([]string{"-c", p, "count=0"}); err == nil {
		t.Fatal("an invalid value must be refused")
	}
}
