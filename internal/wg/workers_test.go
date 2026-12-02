package wg

import (
	"context"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"
)

// countWorkers counts live wireguard encryption workers (one per worker slot
// and device), independent of other goroutines in the test binary.
func countWorkers() int {
	buf := make([]byte, 4<<20)
	n := runtime.Stack(buf, true)
	return strings.Count(string(buf[:n]), "device.(*Device).RoutineEncryption(")
}

func waitWorkers(want int) int {
	deadline := time.Now().Add(3 * time.Second)
	n := countWorkers()
	for n != want && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		n = countWorkers()
	}
	return n
}

func workersForPair(t *testing.T, limit int) int {
	t.Helper()
	SetMaxWorkers(limit)
	if n := waitWorkers(0); n != 0 {
		t.Fatalf("%d workers left over from earlier tests", n)
	}
	server, client := Pair(t, NoiseConfig{})
	want := runtime.NumCPU()
	if limit > 0 && limit < want {
		want = limit
	}
	n := waitWorkers(2 * want) // two devices
	client.Close()
	server.Close()
	return n
}

// Fix #7: per-tunnel goroutines must not grow with the CPU count.
func TestWorkerCap(t *testing.T) {
	defer SetMaxWorkers(0)
	if n := workersForPair(t, 1); n != 2 {
		t.Fatalf("cap 1: %d encryption workers for 2 devices, want 2", n)
	}
	if n, want := workersForPair(t, 0), 2*runtime.NumCPU(); n != want {
		t.Fatalf("uncapped: %d encryption workers, want %d", n, want)
	}
}

func TestSingleWorkerCarriesTraffic(t *testing.T) {
	defer SetMaxWorkers(0)
	SetMaxWorkers(1)
	server, client := Pair(t, NoiseConfig{})
	ln, err := server.VNet().ListenTCP(9100, false)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 32<<10)
		for i := 0; i < 64; i++ {
			c.Write(buf)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := client.DialContext(ctx, "tcp", "10.9.0.1:9100")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if n, err := io.Copy(io.Discard, c); err != nil || n != 2<<20 {
		t.Fatalf("got %d bytes: %v", n, err)
	}
}
