//go:build unix

package warp

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Fix #3: `sudo lightwarp import` must not leave a root-owned store that the
// service user cannot read.
func TestStoreKeepsOwnerWhenRoot(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	dir := t.TempDir()
	const uid, gid = 65534, 65534 // nobody
	if err := os.Chown(dir, uid, gid); err != nil {
		t.Skip(err)
	}
	s, _ := OpenStore(dir)
	if err := s.Add(newAcc(t, 1)); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(newAcc(t, 2)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"accounts.json", ".accounts.lock"} {
		fi, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		st := fi.Sys().(*syscall.Stat_t)
		if st.Uid != uid || st.Gid != gid {
			t.Fatalf("%s owned by %d:%d, want %d:%d", name, st.Uid, st.Gid, uid, gid)
		}
	}
}
