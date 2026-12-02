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
