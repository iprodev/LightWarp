// Package logbuf keeps the most recent log lines in memory so the API can
// show them (the app's log screen).
package logbuf

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Entry is one log record.
type Entry struct {
	Seq   uint64    `json:"seq"`
	Time  time.Time `json:"time"`
	Level string    `json:"level"`
	Msg   string    `json:"msg"`
	Attrs string    `json:"attrs,omitempty"` // key=value pairs, as in the text log
}

// Buffer is a fixed-size ring of entries.
type Buffer struct {
	mu   sync.Mutex
	ring []Entry
	next uint64 // sequence number of the next entry; the first is 1
}

// New keeps up to n entries.
func New(n int) *Buffer {
	return &Buffer{ring: make([]Entry, 0, n), next: 1}
}

func (b *Buffer) add(e Entry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e.Seq = b.next
	b.next++
	if len(b.ring) < cap(b.ring) {
		b.ring = append(b.ring, e)
		return
	}
	b.ring[int((e.Seq-1)%uint64(cap(b.ring)))] = e
}

// Since returns the entries after sequence number after (0 = all kept),
// oldest first, at most limit of the newest (0 = no limit).
func (b *Buffer) Since(after uint64, limit int) []Entry {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.ring)
	out := make([]Entry, 0, n)
	first := b.next - uint64(n) // oldest kept sequence number
	for seq := max(first, after+1); seq < b.next; seq++ {
		out = append(out, b.ring[int((seq-1)%uint64(cap(b.ring)))])
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// Handler passes records to next and keeps a copy in b. Records below level
// are kept only if next is enabled for them.
func (b *Buffer) Handler(next slog.Handler) slog.Handler {
	return &handler{buf: b, next: next}
}

type handler struct {
	buf    *Buffer
	next   slog.Handler
	attrs  []slog.Attr
	groups []string
}

func (h *handler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	var sb strings.Builder
	write := func(a slog.Attr, prefix string) {
		a.Value = a.Value.Resolve()
		if a.Equal(slog.Attr{}) {
			return
		}
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(prefix + a.Key)
		sb.WriteByte('=')
		v := a.Value.String()
		if strings.ContainsAny(v, " \t\"=") || v == "" {
			sb.WriteString(`"` + strings.ReplaceAll(v, `"`, `\"`) + `"`)
		} else {
			sb.WriteString(v)
		}
	}
	for _, a := range h.attrs {
		write(a, "") // keys already carry their group prefix
	}
	prefix := h.prefix()
	r.Attrs(func(a slog.Attr) bool { write(a, prefix); return true })
	h.buf.add(Entry{Time: r.Time, Level: r.Level.String(), Msg: r.Message, Attrs: sb.String()})
	return h.next.Handle(ctx, r)
}

func (h *handler) prefix() string {
	if len(h.groups) == 0 {
		return ""
	}
	return strings.Join(h.groups, ".") + "."
}

func (h *handler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append([]slog.Attr(nil), h.attrs...)
	for _, a := range as {
		a.Key = h.prefix() + a.Key
		c.attrs = append(c.attrs, a)
	}
	c.next = h.next.WithAttrs(as)
	return &c
}

func (h *handler) WithGroup(name string) slog.Handler {
	c := *h
	c.groups = append(append([]string(nil), h.groups...), name)
	c.next = h.next.WithGroup(name)
	return &c
}
