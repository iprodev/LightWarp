package logbuf

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRingKeepsNewest(t *testing.T) {
	b := New(3)
	log := slog.New(b.Handler(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	for _, m := range []string{"a", "b", "c", "d", "e"} {
		log.Info(m)
	}
	got := b.Since(0, 0)
	if len(got) != 3 || got[0].Msg != "c" || got[2].Msg != "e" || got[0].Seq != 3 || got[2].Seq != 5 {
		t.Fatalf("ring: %+v", got)
	}
	if got := b.Since(4, 0); len(got) != 1 || got[0].Msg != "e" {
		t.Fatalf("since 4: %+v", got)
	}
	if got := b.Since(5, 0); len(got) != 0 {
		t.Fatalf("nothing new: %+v", got)
	}
	if got := b.Since(0, 2); len(got) != 2 || got[0].Msg != "d" {
		t.Fatalf("limit: %+v", got)
	}
}

func TestHandlerAttrsAndLevel(t *testing.T) {
	b := New(10)
	var out bytes.Buffer
	log := slog.New(b.Handler(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelInfo})))
	log.Debug("hidden")
	log.With("slot", 3).WithGroup("g").Warn("tunnel down", "err", "no handshake", "n", 2)
	got := b.Since(0, 0)
	if len(got) != 1 {
		t.Fatalf("debug record kept although the log is at info: %+v", got)
	}
	e := got[0]
	if e.Level != "WARN" || e.Msg != "tunnel down" || e.Attrs != `slot=3 g.err="no handshake" g.n=2` {
		t.Fatalf("entry: %+v", e)
	}
	if !strings.Contains(out.String(), "tunnel down") {
		t.Fatal("record not passed on to the text handler")
	}
}
