//go:build !windows && !plan9

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// notifyReload delivers SIGHUP (systemctl reload, kill -HUP, docker kill -s HUP).
func notifyReload(c chan<- os.Signal) { signal.Notify(c, syscall.SIGHUP) }
