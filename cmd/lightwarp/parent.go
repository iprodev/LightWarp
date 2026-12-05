package main

import (
	"context"
	"log/slog"
	"time"
)

// beforeRestart undoes what must not survive an in-place restart (the
// desktop VPN's device and DNS settings); nil when there is nothing.
var beforeRestart func()

// watchParent calls stop once the process pid is gone: an engine the app
// started (possibly with administrator rights, out of the app's reach)
// must not outlive the app and keep the computer's traffic.
func watchParent(ctx context.Context, pid int, log *slog.Logger, stop func()) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !processAlive(pid) {
			log.Info("the app that started LightWarp is gone; stopping", "pid", pid)
			stop()
			return
		}
	}
}
