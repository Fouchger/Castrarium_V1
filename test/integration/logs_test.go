//go:build integration

package integration

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/cache"
)

func newLogStoreTestDeps(t *testing.T, maxEntries int64) *cache.LogStore {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })
	if err := redisClient.Del(ctx, "logs:recent").Err(); err != nil {
		t.Fatalf("clearing logs:recent before test: %v", err)
	}

	return cache.NewLogStore(redisClient, maxEntries)
}

func TestLogStore_ListReturnsNewestFirst(t *testing.T) {
	store := newLogStoreTestDeps(t, 100)
	ctx := context.Background()

	for i, msg := range []string{"first", "second", "third"} {
		entry := cache.LogEntry{Timestamp: time.Now().Add(time.Duration(i) * time.Second), Level: "info", Message: msg}
		if err := store.Append(ctx, entry); err != nil {
			t.Fatalf("Append() returned error: %v", err)
		}
	}

	result, err := store.List(ctx, cache.LogFilter{Take: 100})
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if result.Total != 3 {
		t.Fatalf("Total = %d, want 3", result.Total)
	}
	want := []string{"third", "second", "first"}
	for i, e := range result.Entries {
		if e.Message != want[i] {
			t.Errorf("Entries[%d].Message = %q, want %q", i, e.Message, want[i])
		}
	}
}

func TestLogStore_FiltersByLevelAndSearch(t *testing.T) {
	store := newLogStoreTestDeps(t, 100)
	ctx := context.Background()

	entries := []cache.LogEntry{
		{Level: "debug", Message: "starting up"},
		{Level: "info", Message: "request handled"},
		{Level: "warn", Message: "slow query detected"},
		{Level: "error", Message: "request failed"},
	}
	for _, e := range entries {
		e.Timestamp = time.Now()
		if err := store.Append(ctx, e); err != nil {
			t.Fatalf("Append() returned error: %v", err)
		}
	}

	levelResult, err := store.List(ctx, cache.LogFilter{Levels: []string{"warn", "error"}, Take: 100})
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if levelResult.Total != 2 {
		t.Fatalf("level-filtered Total = %d, want 2", levelResult.Total)
	}
	for _, e := range levelResult.Entries {
		if e.Level != "warn" && e.Level != "error" {
			t.Errorf("unexpected level %q in filtered results", e.Level)
		}
	}

	searchResult, err := store.List(ctx, cache.LogFilter{Search: "request", Take: 100})
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if searchResult.Total != 2 {
		t.Fatalf("search-filtered Total = %d, want 2", searchResult.Total)
	}
}

func TestLogStore_PaginatesWithSkipAndTake(t *testing.T) {
	store := newLogStoreTestDeps(t, 100)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		if err := store.Append(ctx, cache.LogEntry{Timestamp: time.Now(), Level: "info", Message: "line"}); err != nil {
			t.Fatalf("Append() returned error: %v", err)
		}
	}

	page, err := store.List(ctx, cache.LogFilter{Skip: 2, Take: 2})
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if page.Total != 5 {
		t.Errorf("Total = %d, want 5 (unaffected by pagination)", page.Total)
	}
	if len(page.Entries) != 2 {
		t.Errorf("len(Entries) = %d, want 2", len(page.Entries))
	}
}

func TestLogHandler_MirrorsRecordsIntoLogStoreWithAccumulatedAttrs(t *testing.T) {
	store := newLogStoreTestDeps(t, 100)
	ctx := context.Background()

	var discarded discardingWriter
	next := slog.NewTextHandler(&discarded, nil)
	handler := cache.NewLogHandler(next, store)
	logger := slog.New(handler).With("component", "test")

	logger.Warn("something happened", "code", 42)

	result, err := store.List(ctx, cache.LogFilter{Take: 100})
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if result.Total != 1 {
		t.Fatalf("Total = %d, want 1", result.Total)
	}
	entry := result.Entries[0]
	if entry.Level != "warn" {
		t.Errorf("Level = %q, want warn", entry.Level)
	}
	if entry.Message != "something happened" {
		t.Errorf("Message = %q, want %q", entry.Message, "something happened")
	}
	if entry.Attrs["component"] != "test" {
		t.Errorf("Attrs[component] = %v, want the With()-accumulated value \"test\"", entry.Attrs["component"])
	}
	// A round trip through Redis is a JSON round trip -- encoding/json decodes a number into
	// map[string]any as float64, not the int64 slog itself produced for a plain int attr.
	if code, ok := entry.Attrs["code"].(float64); !ok || code != 42 {
		t.Errorf("Attrs[code] = %v, want the call-site attr 42", entry.Attrs["code"])
	}
	if discarded.n == 0 {
		t.Error("the wrapped stdout handler never received the record -- delegation is broken")
	}
}

type discardingWriter struct{ n int }

func (w *discardingWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}

func TestLogStore_TrimsToMaxEntries(t *testing.T) {
	store := newLogStoreTestDeps(t, 3)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		if err := store.Append(ctx, cache.LogEntry{Timestamp: time.Now(), Level: "info", Message: "line"}); err != nil {
			t.Fatalf("Append() returned error: %v", err)
		}
	}

	result, err := store.List(ctx, cache.LogFilter{Take: 100})
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if result.Total != 3 {
		t.Errorf("Total = %d, want 3 (trimmed to maxEntries)", result.Total)
	}
}
