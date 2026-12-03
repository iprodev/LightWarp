package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/iprodev/LightWarp/internal/pool"
)

func fakeAPI(t *testing.T, healthy, count int) *httptest.Server {
	t.Helper()
	st := pool.Status{Count: count, Healthy: healthy}
	for i := 1; i <= count; i++ {
		st.Slots = append(st.Slots, pool.SlotStatus{Index: i, Healthy: i <= healthy})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path == "/api/status" && r.Method == http.MethodGet) || (r.URL.Path == "/api/check" && r.Method == http.MethodPost) {
			json.NewEncoder(w).Encode(st)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func isolateConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(p, []byte("count: 1\n"), 0o644)
	t.Setenv("LIGHTWARP_CONFIG", p)
}

func exitCode(err error) int {
	var es *exitStatus
	switch {
	case err == nil:
		return 0
	case errors.As(err, &es):
		return es.code
	default:
		return 1 // main prints "error:" and exits 1
	}
}

// Docker HEALTHCHECK: exit 0 only when enough tunnels are healthy.
func TestStatusAndTestExitCodes(t *testing.T) {
	isolateConfig(t)
	allOK := fakeAPI(t, 3, 3)
	oneDown := fakeAPI(t, 2, 3)
	for _, cmd := range []struct {
		name string
		run  func([]string) error
	}{{"status", cmdStatus}, {"test", cmdTest}} {
		cases := []struct {
			args []string
			want int
		}{
			{[]string{"--api", allOK.URL, "-q"}, 0},
			{[]string{"--api", oneDown.URL, "-q"}, 1},
			{[]string{"--api", oneDown.URL, "-q", "--min-healthy", "2"}, 0},
			{[]string{"--api", oneDown.URL, "-q", "--min-healthy", "3"}, 1},
			{[]string{"--api", "127.0.0.1:1", "-q"}, 1}, // API unreachable
		}
		for _, c := range cases {
			if got := exitCode(cmd.run(c.args)); got != c.want {
				t.Errorf("%s %v: exit %d, want %d", cmd.name, c.args, got, c.want)
			}
		}
	}
	err := cmdStatus([]string{"--api", oneDown.URL, "-q"})
	if err == nil || err.Error() != "unhealthy: 2 of 3 tunnels healthy, 3 required (not healthy: #3)" {
		t.Fatalf("message: %v", err)
	}
}

// api.listen 0.0.0.0:9090 (the Docker config) must be reached via loopback.
func TestAPIClientUnspecifiedAddress(t *testing.T) {
	isolateConfig(t)
	for in, want := range map[string]string{
		"0.0.0.0:9090":   "http://127.0.0.1:9090",
		"[::]:9090":      "http://[::1]:9090",
		":9090":          "http://127.0.0.1:9090",
		"10.0.0.5:9090":  "http://10.0.0.5:9090",
		"http://x:1/api": "http://x:1/api",
	} {
		c, _, err := newAPIClient([]string{"--api", in}, "status")
		if err != nil {
			t.Fatal(err)
		}
		if c.base != want {
			t.Errorf("%s -> %s, want %s", in, c.base, want)
		}
	}
}
