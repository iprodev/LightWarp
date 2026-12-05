package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestWatchParent(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Fatal("this process is not alive")
	}
	// A short-lived child stands in for the app.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "exit")
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	stopped := make(chan struct{})
	go watchParent(context.Background(), pid, slog.New(slog.NewTextHandler(io.Discard, nil)), func() { close(stopped) })
	_ = cmd.Wait()
	if processAlive(pid) {
		t.Fatal("a finished process counts as alive")
	}
	select {
	case <-stopped:
	case <-time.After(6 * time.Second):
		t.Fatal("watchParent did not notice the parent exiting")
	}
}
