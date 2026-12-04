//go:build windows || plan9

package main

import "os"

// notifyReload: there is no SIGHUP here; use `lightwarp reload` (API).
func notifyReload(chan<- os.Signal) {}
