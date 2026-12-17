// Original Castrarium work -- not a port. Backs the Logs settings tab (#133) with a capped
// Redis list instead of real Seerr's own winston-written JSON log file (server/routes/settings/
// index.ts's GET /settings/logs, read this session at seerr-team/seerr commit
// 18a90b4ed962cc56abc9087e305da5c18a3c7275) -- see migration 0011/scheduler.go's own doc comments
// and #133's tracking issue for the full reasoning (fits the existing "ephemeral operational
// data lives in Redis" pattern this package already uses for sessions/rate-limits; avoids
// inflating Postgres with high-frequency semi-structured writes; survives a process restart,
// unlike a pure in-memory buffer). The level-cascading filter semantics (choosing "warn" also
// includes "error") match upstream's own switch/fallthrough in that same file.
package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// LogEntry is one structured log line, as captured by LogHandler and returned by LogStore.List.
type LogEntry struct {
	Timestamp time.Time      `json:"timestamp"`
	Level     string         `json:"level"` // "debug"/"info"/"warn"/"error", lowercased
	Message   string         `json:"message"`
	Attrs     map[string]any `json:"attrs,omitempty"`
}

// LogFilter narrows LogStore.List's results. A nil/empty Levels means every level.
type LogFilter struct {
	Levels []string
	Search string
	Skip   int
	Take   int
}

// LogResult is one page of LogStore.List's results. Total is the count matching Levels/Search,
// before Skip/Take are applied -- what the Logs tab needs to compute a page count.
type LogResult struct {
	Entries []LogEntry
	Total   int
}

// LogStore is a capped, most-recent-first Redis list of structured log entries. internal/jobs
// and the main logger are its callers' -- see cmd/castrarium/main.go for how LogHandler wires
// one in.
type LogStore struct {
	client     *redis.Client
	maxEntries int64
}

// NewLogStore builds a LogStore backed by client, keeping only the most recent maxEntries log
// lines -- older ones are dropped (LTRIM), not an error.
func NewLogStore(client *redis.Client, maxEntries int64) *LogStore {
	return &LogStore{client: client, maxEntries: maxEntries}
}

// Append adds entry to the log, trimming the list back down to maxEntries if it grew past that.
func (s *LogStore) Append(ctx context.Context, entry LogEntry) error {
	payload, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encoding log entry: %w", err)
	}

	pipe := s.client.Pipeline()
	pipe.RPush(ctx, logsKey(), payload)
	pipe.LTrim(ctx, logsKey(), -s.maxEntries, -1)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("appending log entry: %w", err)
	}
	return nil
}

// List returns the entries matching filter, newest first, paginated by filter.Skip/Take.
func (s *LogStore) List(ctx context.Context, filter LogFilter) (*LogResult, error) {
	raw, err := s.client.LRange(ctx, logsKey(), 0, -1).Result()
	if err != nil {
		return nil, fmt.Errorf("reading log entries: %w", err)
	}

	levels := make(map[string]bool, len(filter.Levels))
	for _, l := range filter.Levels {
		levels[l] = true
	}
	search := strings.ToLower(filter.Search)

	matched := make([]LogEntry, 0, len(raw))
	for i := len(raw) - 1; i >= 0; i-- { // raw is oldest-first (RPush appends); want newest-first
		var entry LogEntry
		if err := json.Unmarshal([]byte(raw[i]), &entry); err != nil {
			continue // a malformed stored entry shouldn't fail the whole request
		}
		if len(levels) > 0 && !levels[entry.Level] {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(entry.Message), search) {
			continue
		}
		matched = append(matched, entry)
	}

	total := len(matched)
	start := filter.Skip
	if start > total {
		start = total
	}
	end := start + filter.Take
	if end > total || filter.Take <= 0 {
		end = total
	}
	return &LogResult{Entries: matched[start:end], Total: total}, nil
}

func logsKey() string { return "logs:recent" }
