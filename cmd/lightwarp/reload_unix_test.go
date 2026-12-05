//go:build linux || darwin || freebsd

package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	xproxy "golang.org/x/net/proxy"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

func socksWhoami(addr, user, pass string) (string, error) {
	var auth *xproxy.Auth
	if user != "" {
		auth = &xproxy.Auth{User: user, Password: pass}
	}
	d, _ := xproxy.SOCKS5("tcp", addr, auth, xproxy.Direct)
	hc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: d.(xproxy.ContextDialer).DialContext}}
	resp, err := hc.Get("http://" + fakewarp.ServerIP + "/whoami")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// SIGHUP re-reads the config file in the running process: a password set in
// the file is enforced without a restart; a broken file is ignored.
func TestSIGHUPReload(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "lightwarp")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	edge, err := fakewarp.Start(1)
	if err != nil {
		t.Fatal(err)
	}
	defer edge.Close()
	store, err := warp.OpenStore(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	store.Add(edge.Accounts...)
	socks, apiPort := freePort(t), freePort(t)
	write := func(extra string) {
		cfg := fmt.Sprintf("data_dir: %s\ncount: 1\nsocks_base_port: %d\npool:\n  socks: \"\"\n  http: \"\"\napi:\n  listen: 127.0.0.1:%d\nwarp:\n  auto_register: false\ntunnel:\n  endpoints: [%q]\nhealth:\n  url: %s\n%s",
			filepath.Join(dir, "data"), socks, apiPort, edge.Endpoint(), edge.TraceURL(), extra)
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	logs := &syncBuffer{}
	cmd := exec.Command(bin, "run", "-c", filepath.Join(dir, "config.yaml"))
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		if t.Failed() {
			t.Log(logs.String())
		}
	}()
	addr := fmt.Sprintf("127.0.0.1:%d", socks)
	waitOK := func(what string, fn func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !fn() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %s", what)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	waitOK("tunnel up without auth", func() bool { b, err := socksWhoami(addr, "", ""); return err == nil && b != "" })

	write("auth:\n  username: alice\n  password: s3cret\n")
	if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	waitOK("password enforced after SIGHUP", func() bool { _, err := socksWhoami(addr, "", ""); return err != nil })
	if _, err := socksWhoami(addr, "alice", "s3cret"); err != nil {
		t.Fatalf("new password after reload: %v", err)
	}

	// A broken file is rejected; the running settings stay.
	write("cuont: 3\n") // typo: unknown key
	_ = cmd.Process.Signal(syscall.SIGHUP)
	waitOK("reload error logged", func() bool { return strings.Contains(logs.String(), "reload failed") })
	if _, err := socksWhoami(addr, "alice", "s3cret"); err != nil {
		t.Fatalf("credentials lost after a failed reload: %v", err)
	}
}

// syncBuffer collects the subprocess's log while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// The API over TLS: `lightwarp link` prints the pinned fingerprint, the CLI
// reaches the API over HTTPS, and POST /api/restart re-executes the process
// in place (same PID) with the file's new settings.
func TestRestartAndTLS(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "lightwarp")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	edge, err := fakewarp.Start(1)
	if err != nil {
		t.Fatal(err)
	}
	defer edge.Close()
	data := filepath.Join(dir, "data")
	store, err := warp.OpenStore(data)
	if err != nil {
		t.Fatal(err)
	}
	store.Add(edge.Accounts...)
	socks, apiPort := freePort(t), freePort(t)
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := fmt.Sprintf("data_dir: %s\ncount: 1\nsocks_base_port: %d\npool:\n  socks: \"\"\n  http: \"\"\napi:\n  listen: 127.0.0.1:%d\n  token: tok\n  tls: true\nwarp:\n  auto_register: false\ntunnel:\n  endpoints: [%q]\nhealth:\n  url: %s\n",
		data, socks, apiPort, edge.Endpoint(), edge.TraceURL())
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{}
	cmd := exec.Command(bin, "run", "-c", cfgPath)
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		if t.Failed() {
			t.Log(logs.String())
		}
	}()
	waitOK := func(what string, fn func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !fn(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %s", what)
			}
		}
	}
	status := func() (string, error) {
		out, err := exec.Command(bin, "status", "-c", cfgPath).CombinedOutput()
		return string(out), err
	}
	waitOK("status over HTTPS", func() bool { out, err := status(); return err == nil && strings.Contains(out, "1/1 healthy") })

	out, err := exec.Command(bin, "link", "-c", cfgPath).Output()
	if err != nil {
		t.Fatal(err)
	}
	fp, _ := api.CertFingerprint(data)
	if link := strings.TrimSpace(string(out)); !strings.HasPrefix(link, fmt.Sprintf("lightwarp://127.0.0.1:%d?", apiPort)) ||
		!strings.Contains(link, "fp="+fp) || !strings.Contains(link, "token=tok") || len(fp) != 64 {
		t.Fatalf("link %q (fingerprint %s)", link, fp)
	}

	// A wrong pin is refused by the CLI.
	certPath := filepath.Join(data, api.CertFile)
	realCert, _ := os.ReadFile(certPath)
	if err := os.WriteFile(certPath, []byte("-----BEGIN CERTIFICATE-----\nMA==\n-----END CERTIFICATE-----\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := status(); err == nil || !strings.Contains(out, "certificate") {
		t.Fatalf("status with a wrong pin: %v %s", err, out)
	}
	if err := os.WriteFile(certPath, realCert, 0o644); err != nil {
		t.Fatal(err)
	}

	// Settings that need a restart: change count via config set, restart via the API.
	if out, err := exec.Command(bin, "config", "set", "-c", cfgPath, "count=2", "socks_base_port="+fmt.Sprint(socks)).CombinedOutput(); err != nil {
		t.Fatalf("config set: %v %s", err, out)
	}
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	req, _ := http.NewRequest("POST", fmt.Sprintf("https://127.0.0.1:%d/api/restart", apiPort), nil)
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("restart: HTTP %d", resp.StatusCode)
	}
	waitOK("restarted", func() bool { return strings.Count(logs.String(), "LightWarp starting") == 2 })
	if !strings.Contains(logs.String(), "tunnels=2") {
		t.Fatal("the new process did not use the changed file")
	}
	// Same PID, serving again (with the same pinned certificate).
	waitOK("status after restart", func() bool { out, _ := status(); return strings.Contains(out, "1/2 healthy") }) // one account for two tunnels
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", cmd.Process.Pid)); err == nil && !strings.Contains(string(b), "run") {
		t.Fatalf("PID %d now runs %q", cmd.Process.Pid, b)
	}
}
