// Package safe keeps one misbehaving goroutine from taking the whole process
// down. Every tunnel and proxy lives in a single process, so an unrecovered
// panic while serving one client would drop all of them.
package safe

import (
	"log/slog"
	"runtime/debug"
)

// Recover must be deferred directly: it turns a panic into an error log entry
// with the stack trace.
func Recover(log *slog.Logger, what string) {
	if r := recover(); r != nil {
		if log == nil {
			log = slog.Default()
		}
		log.Error("recovered from a panic; please report this as a bug", "in", what, "panic", r, "stack", string(debug.Stack()))
	}
}

// Go runs fn in a new goroutine with Recover.
func Go(log *slog.Logger, what string, fn func()) {
	go func() {
		defer Recover(log, what)
		fn()
	}()
}
