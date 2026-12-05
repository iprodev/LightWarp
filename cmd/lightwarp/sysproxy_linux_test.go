//go:build linux && !android

package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A stand-in for gsettings that keeps values in files.
const fakeGsettings = `#!/bin/sh
dir="$FAKE_GSETTINGS"
f="$dir/$2 $3"
case "$1" in
get) if [ -f "$f" ]; then cat "$f"; else echo "''"; fi ;;
set) printf '%s' "$4" > "$f" ;;
reset) rm -f "$f" ;;
esac
`

func TestSysproxyGnome(t *testing.T) {
	bin, store := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gsettings"), []byte(fakeGsettings), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_GSETTINGS", store)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	get := func(schema, key string) string {
		b, _ := os.ReadFile(filepath.Join(store, schema+" "+key))
		return string(b)
	}
	put := func(schema, key, v string) {
		if err := os.WriteFile(filepath.Join(store, schema+" "+key), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(gnomeProxy, "mode", "'auto'")
	put(gnomeProxy+".http", "host", "'corp.example'")
	put(gnomeProxy+".http", "port", "3128")

	status := func() sysproxyStatus {
		out := captureStdout(t, func() error { return cmdSysproxy([]string{"status"}) })
		var st sysproxyStatus
		if err := json.Unmarshal([]byte(out), &st); err != nil {
			t.Fatalf("status output %q: %v", out, err)
		}
		return st
	}
	if st := status(); st.Enabled || st.Ours {
		t.Fatalf("before: %+v", st)
	}
	captureStdout(t, func() error {
		return cmdSysproxy([]string{"on", "--http", "127.0.0.1:41000", "--socks", "127.0.0.1:40000"})
	})
	if get(gnomeProxy, "mode") != "manual" || get(gnomeProxy+".http", "host") != "127.0.0.1" ||
		get(gnomeProxy+".https", "port") != "41000" || get(gnomeProxy+".socks", "port") != "40000" {
		t.Fatalf("not applied: mode=%s http=%s", get(gnomeProxy, "mode"), get(gnomeProxy+".http", "host"))
	}
	if !strings.Contains(get(gnomeProxy, "ignore-hosts"), "'192.168.0.0/16'") {
		t.Fatalf("ignore-hosts = %s", get(gnomeProxy, "ignore-hosts"))
	}
	if st := status(); !st.Enabled || !st.Ours || st.Server != "127.0.0.1:41000" || st.HTTP != "127.0.0.1:41000" {
		t.Fatalf("after on: %+v", st)
	}
	// A second "on" (another port) keeps the original settings as the backup.
	captureStdout(t, func() error { return cmdSysproxy([]string{"on", "--http", "127.0.0.1:41001"}) })
	captureStdout(t, func() error { return cmdSysproxy([]string{"off"}) })
	if get(gnomeProxy, "mode") != "'auto'" || get(gnomeProxy+".http", "host") != "'corp.example'" || get(gnomeProxy+".http", "port") != "3128" {
		t.Fatalf("not restored: mode=%s host=%s port=%s", get(gnomeProxy, "mode"), get(gnomeProxy+".http", "host"), get(gnomeProxy+".http", "port"))
	}
	if st := status(); st.Ours {
		t.Fatalf("after off: %+v", st)
	}
	if out := captureStdout(t, func() error { return cmdSysproxy([]string{"off"}) }); !strings.Contains(out, "not set by LightWarp") {
		t.Fatalf("second off: %q", out)
	}
}

func captureStdout(t *testing.T, fn func() error) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	ferr := fn()
	os.Stdout = old
	w.Close()
	out, _ := io.ReadAll(r)
	if ferr != nil {
		t.Fatalf("%v (output %q)", ferr, out)
	}
	return string(out)
}
