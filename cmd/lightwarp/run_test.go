package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fix #2: `run` refuses an exposed proxy without a password before it
// touches anything, and starts once allow_open_proxy is set explicitly.
func TestRunRefusesOpenProxy(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	data := filepath.Join(dir, "data")
	os.WriteFile(cfg, []byte("data_dir: "+data+"\npool:\n  socks: 0.0.0.0:40000\n"), 0o600)
	err := cmdRun([]string{"-c", cfg})
	if err == nil || !strings.Contains(err.Error(), "refusing to start an open proxy") || !strings.Contains(err.Error(), "pool.socks") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatal("the data directory was created before the check")
	}
	// --listen on the command line counts too.
	os.WriteFile(cfg, []byte("data_dir: "+data+"\n"), 0o600)
	if err := cmdRun([]string{"-c", cfg, "--listen", "0.0.0.0"}); err == nil || !strings.Contains(err.Error(), "(listen)") {
		t.Fatalf("--listen 0.0.0.0: %v", err)
	}
}

func TestConfigCheck(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	os.WriteFile(cfg, []byte("listen: 0.0.0.0\n"), 0o600)
	if err := cmdConfig([]string{"check", "-c", cfg}); err == nil {
		t.Fatal("open proxy passed config check")
	}
	os.WriteFile(cfg, []byte("listen: 0.0.0.0\nauth:\n  username: u\n  password: p\n"), 0o600)
	if err := cmdConfig([]string{"check", "-c", cfg}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(cfg, []byte("count: 0\n"), 0o600)
	if err := cmdConfig([]string{"check", "-c", cfg}); err == nil {
		t.Fatal("invalid config passed")
	}
}
