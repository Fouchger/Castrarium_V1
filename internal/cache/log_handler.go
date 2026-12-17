package cache

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// LogHandler is an slog.Handler that mirrors every record it handles into a LogStore, in
// addition to delegating to next (typically the process's normal stdout handler) -- so the Logs
// settings tab (#133) needs no change to how Castrarium already logs to stdout, just one more
// sink alongside it.
type LogHandler struct {
	next  slog.Handler
	store *LogStore
	attrs []slog.Attr
}

// NewLogHandler builds a LogHandler wrapping next, mirroring records into store.
func NewLogHandler(next slog.Handler, store *LogStore) *LogHandler {
	return &LogHandler{next: next, store: store}
}

func (h *LogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *LogHandler) Handle(ctx context.Context, record slog.Record) error {
	attrs := make(map[string]any, len(h.attrs)+record.NumAttrs())
	for _, a := range h.attrs {
		attrs[a.Key] = a.Value.Any()
	}
	record.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})

	entry := LogEntry{
		Timestamp: record.Time,
		Level:     strings.ToLower(record.Level.String()),
		Message:   record.Message,
	}
	if len(attrs) > 0 {
		entry.Attrs = attrs
	}

	// A Redis hiccup must never take application logging down with it -- next.Handle below
	// (normally stdout) still runs regardless of whether this mirror succeeds.
	storeCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_ = h.store.Append(storeCtx, entry)

	return h.next.Handle(ctx, record)
}

func (h *LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	merged = append(merged, h.attrs...)
	merged = append(merged, attrs...)
	return &LogHandler{next: h.next.WithAttrs(attrs), store: h.store, attrs: merged}
}

func (h *LogHandler) WithGroup(name string) slog.Handler {
	return &LogHandler{next: h.next.WithGroup(name), store: h.store, attrs: h.attrs}
}
