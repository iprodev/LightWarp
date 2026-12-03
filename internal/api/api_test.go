package api

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/iprodev/LightWarp/internal/pool"
)

type fakeBackend struct {
	st      pool.Status
	rotated int
}

func (f *fakeBackend) Status() pool.Status { return f.st }
func (f *fakeBackend) Check(int) error     { return nil }
func (f *fakeBackend) Rotate(n int) error {
	if n > len(f.st.Slots) {
		return errors.New("no such slot")
	}
	f.rotated = n
	return nil
}
func (f *fakeBackend) Replace(int) error { return nil }

func exposedStatus() pool.Status {
	return pool.Status{
		Count: 2, Healthy: 1, PoolSocks: "0.0.0.0:40000", PoolHTTP: "127.0.0.1:41000",
		Slots: []pool.SlotStatus{
			{Index: 1, Socks: "0.0.0.0:40001", HTTP: "0.0.0.0:41001", Healthy: true, ExitIP: "104.28.1.1"},
			{Index: 2, Socks: "0.0.0.0:40002", Healthy: false},
		},
	}
}

func start(t *testing.T, s *Server) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	if err := s.Start(addr); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return "http://" + addr
}

func get(t *testing.T, url, host, token string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if host != "" {
		req.Host = host
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// Fix #6: exported URLs must never contain 0.0.0.0.
func TestExportReplacesUnspecifiedAddress(t *testing.T) {
	be := &fakeBackend{st: exposedStatus()}

	// 1. public_host from the config wins over everything but ?host=.
	base := start(t, &Server{Pool: be, PublicHost: "203.0.113.7", Auth: [2]string{"u", "p@ss"}})
	_, body := get(t, base+"/api/export", "", "")
	if !strings.Contains(body, "socks5://u:p%40ss@203.0.113.7:40001") || strings.Contains(body, "0.0.0.0") {
		t.Fatalf("public_host not used:\n%s", body)
	}
	_, body = get(t, base+"/api/export?host=proxy.example.com&healthy=1", "", "")
	if strings.TrimSpace(body) != "socks5://u:p%40ss@proxy.example.com:40001\nhttp://u:p%40ss@proxy.example.com:41001" {
		t.Fatalf("?host= / healthy filter:\n%s", body)
	}

	// 2. Without public_host: the host the API was reached at.
	base = start(t, &Server{Pool: be})
	_, body = get(t, base+"/api/export?format=json", "198.51.100.2:9090", "")
	var out struct {
		PoolSocks string `json:"pool_socks"`
		PoolHTTP  string `json:"pool_http"`
		Proxies   []struct{ URL string }
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if out.PoolSocks != "socks5://198.51.100.2:40000" || out.PoolHTTP != "http://127.0.0.1:41000" || out.Proxies[0].URL != "socks5://198.51.100.2:40001" {
		t.Fatalf("request host not used: %+v", out)
	}

	// 3. Called via loopback: the outbound IP, still never 0.0.0.0.
	_, body = get(t, base+"/api/export", "", "")
	if strings.Contains(body, "0.0.0.0") {
		t.Fatalf("0.0.0.0 leaked:\n%s", body)
	}
}

func TestAPITokenAndActions(t *testing.T) {
	be := &fakeBackend{st: exposedStatus()}
	base := start(t, &Server{Pool: be, Token: "s3cret"})
	if code, _ := get(t, base+"/api/status", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("status without token: %d", code)
	}
	if code, _ := get(t, base+"/api/status", "", "s3cret"); code != http.StatusOK {
		t.Fatalf("status with token: %d", code)
	}
	if code, _ := get(t, base+"/healthz", "", ""); code != http.StatusOK {
		t.Fatalf("healthz: %d", code)
	}
	req, _ := http.NewRequest("POST", base+"/api/slots/2/rotate", nil)
	req.Header.Set("Authorization", "Bearer s3cret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || be.rotated != 2 {
		t.Fatalf("rotate: %d %d", resp.StatusCode, be.rotated)
	}
	code, body := get(t, base+"/metrics", "", "s3cret")
	if code != http.StatusOK || !strings.Contains(body, `lightwarp_tunnel_up{slot="1"} 1`) {
		t.Fatalf("metrics: %d\n%s", code, body)
	}
}

func TestHealthzMin(t *testing.T) {
	be := &fakeBackend{st: exposedStatus()} // 1 of 2 healthy
	base := start(t, &Server{Pool: be})
	for q, want := range map[string]int{"": 200, "?min=1": 200, "?min=2": 503, "?min=all": 503, "?min=x": 400} {
		if code, _ := get(t, base+"/healthz"+q, "", ""); code != want {
			t.Errorf("healthz%s: %d, want %d", q, code, want)
		}
	}
}
