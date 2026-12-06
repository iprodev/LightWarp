package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/testutil/fakewarp"
	"github.com/iprodev/LightWarp/internal/warp"
)

// `lightwarp manage` handles accounts and settings with LightWarp off,
// against a fake WARP API.
func TestManageOffline(t *testing.T) {
	fapi, err := fakewarp.StartAPI(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fapi.Close)
	oldURL := warp.BaseURL
	warp.BaseURL = fapi.URL
	t.Cleanup(func() { warp.BaseURL = oldURL })

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	file := fmt.Sprintf("# app config\ndata_dir: %s\ncount: 2 # tunnels\nwarp:\n  auto_register: false\n  register_delay: 1ms\n", filepath.Join(dir, "data"))
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	run := func(op string, args ...string) any {
		t.Helper()
		out, err := manage(ctx, path, op, args, strings.NewReader(""))
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		// What the app reads: the same JSON as the API.
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		_ = json.Unmarshal(b, &v)
		return v
	}

	if got := run("accounts"); len(got.([]any)) != 0 {
		t.Fatalf("accounts before registering: %v", got)
	}
	added := run("register", "2").(map[string]any)["added"].([]any)
	if len(added) != 2 || fapi.Devices() != 2 {
		t.Fatalf("register 2: %v, devices %d", added, fapi.Devices())
	}
	list := run("accounts").([]any)
	if len(list) != 2 {
		t.Fatalf("accounts: %v", list)
	}
	first := list[0].(map[string]any)
	if slot, _ := first["slot"].(float64); first["state"] != "ok" || slot != 0 {
		t.Fatalf("an account without a running pool: %v", first)
	}
	run("remove", first["id"].(string), "unregister")
	if n := len(run("accounts").([]any)); n != 1 || fapi.Devices() != 1 {
		t.Fatalf("after remove: %d accounts, %d devices", n, fapi.Devices())
	}

	info := run("info").(map[string]any)
	if info["config_path"] != path || info["data_dir"] != filepath.Join(dir, "data") || info["pid"] != nil && info["pid"] != 0.0 {
		t.Fatalf("info: %v", info)
	}
	cfg := run("config").(map[string]any)
	if cfg["values"].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("config: %v", cfg)
	}
	run("config-patch", `{"count": 4}`)
	if _, err := manage(ctx, path, "config-patch", nil, strings.NewReader(`{"count": 3}`)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "count: 3 # tunnels") {
		t.Fatalf("patched file lost its comment:\n%s", b)
	}

	// An invalid file is refused, and the old one kept.
	if _, err := manage(ctx, path, "config-save", nil, strings.NewReader("count: -1\n")); !errors.Is(err, api.ErrBadRequest) {
		t.Fatalf("invalid config: %v", err)
	}
	if _, err := manage(ctx, path, "config-save", nil, strings.NewReader(string(b)+"log_level: debug\n")); err != nil {
		t.Fatal(err)
	}

	// A broken file can still be read and fixed, but accounts wait for it.
	if err := os.WriteFile(path, []byte("count: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg := run("config").(map[string]any); cfg["yaml"] != "count: [\n" {
		t.Fatalf("broken config: %v", cfg)
	}
	if _, err := manage(ctx, path, "accounts", nil, nil); err == nil {
		t.Fatal("accounts with a broken config should fail")
	}
	if _, err := manage(ctx, path, "config-save", nil, strings.NewReader(file)); err != nil {
		t.Fatal(err)
	}
	if n := len(run("accounts").([]any)); n != 1 {
		t.Fatalf("accounts after fixing the file: %d", n)
	}
	if _, err := manage(ctx, path, "nope", nil, nil); !errors.Is(err, errUnknownOp) {
		t.Fatalf("unknown op: %v", err)
	}
}
