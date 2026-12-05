//go:build !windows

package main

import (
	"os"
	"syscall"
)

// chownLike gives path the owner of the file described by st (works when
// running as root; a no-op otherwise).
func chownLike(path string, st os.FileInfo) {
	if s, ok := st.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 {
		_ = os.Chown(path, int(s.Uid), int(s.Gid))
	}
}
