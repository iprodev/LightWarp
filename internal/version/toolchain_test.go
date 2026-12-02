package version

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func goVersion(s string) []int {
	s = strings.TrimPrefix(strings.TrimSpace(s), "go")
	var out []int
	for _, p := range strings.Split(s, ".") {
		n, err := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func less(a, b []int) bool {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// Release binaries must be built with at least the patched toolchain pinned
// in go.mod; v0.1.0 shipped with go1.26.0 and its known vulnerabilities.
func TestBuiltWithPinnedToolchain(t *testing.T) {
	f, err := os.Open("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var pinned string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "toolchain "); ok {
			pinned = v
		}
	}
	if pinned == "" {
		t.Fatal("go.mod has no toolchain directive")
	}
	have := runtime.Version()
	if !strings.HasPrefix(have, "go") {
		t.Skipf("development toolchain %s", have)
	}
	if less(goVersion(have), goVersion(pinned)) {
		t.Fatalf("built with %s, go.mod pins %s", have, pinned)
	}
}
