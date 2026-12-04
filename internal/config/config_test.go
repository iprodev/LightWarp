package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// The commented sample printed by `lightwarp config` must parse and match
// the built-in defaults exactly.
func TestSampleMatchesDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(Sample), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	if err := want.Validate(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sample != defaults\n got: %+v\nwant: %+v", got, want)
	}
}

func TestLoadOverridesAndErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "c.yaml")
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	c, err := Load(write("count: 12\ntunnel:\n  tcp_buffer_max: 1MiB\nhealth:\n  interval: 2m\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Count != 12 || c.Tunnel.TCPBufferMax != 1<<20 || c.Health.Interval != 2*time.Minute || c.SocksBasePort != 40001 {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{
		"count: 0\n",
		"cuont: 3\n", // typo must be rejected
		"listen: localhost\n",
		"pool:\n  strategy: fastest\n",
		"socks_base_port: 40001\nhttp_base_port: 40003\ncount: 5\n",
		"tunnel:\n  dns: [cloudflare]\n",
		"tunnel:\n  ip_preference: ipv7\n",
	} {
		if _, err := Load(write(bad)); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
	if _, err := Load(write("")); err != nil {
		t.Fatalf("empty file: %v", err)
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"4MiB": 4 << 20, "512k": 512 << 10, "1.5g": 3 << 29, "100": 100, "0": 0} {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("%s: %d %v", in, got, err)
		}
	}
}

func TestDockerConfigLoads(t *testing.T) {
	c, err := Load("../../packaging/docker/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.DataDir != "/data" || c.Listen != "0.0.0.0" || c.API.Listen != "0.0.0.0:9090" {
		t.Fatalf("%+v", c)
	}
}

// Fix #2: every listener counts, not only "listen", and the API needs a
// token when it is reachable from other hosts.
func TestOpenListeners(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Config)
		open int
	}{
		{"defaults are local", func(*Config) {}, 0},
		{"exposed per-tunnel ports", func(c *Config) { c.Listen = "0.0.0.0" }, 1},
		{"exposed pool socks only", func(c *Config) { c.Pool.Socks = "0.0.0.0:40000" }, 1},
		{"exposed pool http on all interfaces", func(c *Config) { c.Pool.HTTP = ":41000" }, 1},
		{"exposed api without token", func(c *Config) { c.API.Listen = "[::]:9090" }, 1},
		{"exposed api with token", func(c *Config) { c.API.Listen = "0.0.0.0:9090"; c.API.Token = "t" }, 0},
		{"auth protects proxies", func(c *Config) {
			c.Listen, c.Pool.Socks, c.Pool.HTTP = "0.0.0.0", "0.0.0.0:40000", "0.0.0.0:41000"
			c.Auth.Username, c.Auth.Password = "u", "p"
		}, 0},
		{"per-tunnel ports off", func(c *Config) { c.Listen = "0.0.0.0"; c.SocksBasePort = 0 }, 0},
		{"localhost name", func(c *Config) { c.Pool.Socks = "localhost:40000" }, 0},
		{"everything open", func(c *Config) {
			c.Listen, c.Pool.Socks, c.Pool.HTTP, c.API.Listen = "0.0.0.0", "0.0.0.0:40000", "0.0.0.0:41000", "0.0.0.0:9090"
		}, 4},
	}
	for _, tc := range cases {
		c := Default()
		tc.edit(c)
		if got := c.OpenListeners(); len(got) != tc.open {
			t.Errorf("%s: open = %v", tc.name, got)
		}
		err := c.CheckExposure()
		if (err != nil) != (tc.open > 0) {
			t.Errorf("%s: CheckExposure = %v", tc.name, err)
		}
		c.AllowOpenProxy = true
		if err := c.CheckExposure(); err != nil {
			t.Errorf("%s: allow_open_proxy did not allow: %v", tc.name, err)
		}
	}
}

func TestTransportValidation(t *testing.T) {
	c := Default()
	c.Tunnel.Transport = ""
	if err := c.Validate(); err != nil || c.Tunnel.Transport != TransportWireGuard {
		t.Fatalf("empty transport: %v %q", err, c.Tunnel.Transport)
	}
	c.Tunnel.Transport = "openvpn"
	if err := c.Validate(); err == nil {
		t.Fatal("unknown transport accepted")
	}
	c.Tunnel.Transport = TransportMASQUE
	c.Tunnel.Masque.Endpoints = []string{"162.159.198.1"}
	if err := c.Validate(); err == nil {
		t.Fatal("MASQUE endpoint without port accepted")
	}
}

// config.example.yaml in the repository is the printed sample.
func TestExampleFileIsSample(t *testing.T) {
	b, err := os.ReadFile("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != Sample {
		t.Fatal("config.example.yaml differs from config.Sample; run: go run ./cmd/lightwarp config > config.example.yaml")
	}
}
