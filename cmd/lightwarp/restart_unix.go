//go:build !windows

package main

import (
	"os"
	"syscall"
	"time"
)

// restartSelf returns a function that replaces the process with a fresh
// copy of itself (same PID, arguments and environment) shortly after it
// returns, so the API can still answer.
func restartSelf() func() error {
	return func() error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		go func() {
			time.Sleep(500 * time.Millisecond)
			if beforeRestart != nil {
				beforeRestart()
			}
			_ = syscall.Exec(exe, os.Args, os.Environ())
		}()
		return nil
	}
}
