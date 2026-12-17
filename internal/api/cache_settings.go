// Original Castrarium work -- not a port. #133's Cache settings tab: real Redis key-count stats
// for the categories Castrarium actually has (rate-limit state, the new Logs list), not 1:1
// parity with real Seerr's own Cache tab, which also covers an in-process API cache, an image
// disk cache, and a DNS cache -- Castrarium has none of those three, and building them is its
// own, unrelated epic, not a side effect of this settings-tab slice (see #133's tracking issue).
//
// Session keys are deliberately shown as count-only, never flushable from here -- flushing them
// would force-log-out every signed-in user, a real and separately-dangerous admin action that
// doesn't belong lumped under a generic "flush cache" button the way an API-cache flush does.
package api

import (
	"context"
	"net/http"

	"github.com/redis/go-redis/v9"
)

// CacheCategory is one flushable-or-not key group, as GET /settings/cache returns it.
type CacheCategory struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	KeyCount  int    `json:"keyCount"`
	Flushable bool   `json:"flushable"`
}

// CacheSettingsInfo is what GET /settings/cache returns.
type CacheSettingsInfo struct {
	Reachable  bool            `json:"reachable"`
	Categories []CacheCategory `json:"categories"`
}

type cacheCategoryDef struct {
	id        string
	name      string
	pattern   string
	flushable bool
}

var cacheCategories = []cacheCategoryDef{
	{"sessions", "Sessions", "session:*", false},
	{"ratelimits", "Login Rate Limits", "ratelimit:*", true},
	{"logs", "Recent Logs", "logs:*", true},
}

// CacheSettingsHandler exposes #133's Cache settings tab over HTTP. Must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), same as every other /settings/* route.
type CacheSettingsHandler struct {
	Redis *redis.Client
}

// Get handles GET /settings/cache.
func (h *CacheSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := h.Redis.Ping(ctx).Err(); err != nil {
		writeJSON(w, http.StatusOK, CacheSettingsInfo{Reachable: false})
		return
	}

	categories := make([]CacheCategory, 0, len(cacheCategories))
	for _, c := range cacheCategories {
		count, err := countKeys(ctx, h.Redis, c.pattern)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "counting cache keys")
			return
		}
		categories = append(categories, CacheCategory{ID: c.id, Name: c.name, KeyCount: count, Flushable: c.flushable})
	}
	writeJSON(w, http.StatusOK, CacheSettingsInfo{Reachable: true, Categories: categories})
}

// Flush handles POST /settings/cache/{id}/flush.
func (h *CacheSettingsHandler) Flush(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var category *cacheCategoryDef
	for _, c := range cacheCategories {
		if c.id == id {
			category = &c
			break
		}
	}
	if category == nil {
		writeJSONError(w, http.StatusNotFound, "cache category not found")
		return
	}
	if !category.flushable {
		writeJSONError(w, http.StatusForbidden, "this category cannot be flushed from here")
		return
	}

	ctx := r.Context()
	if err := deleteKeysMatching(ctx, h.Redis, category.pattern); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "flushing cache")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// countKeys counts keys matching pattern via SCAN (never KEYS, which blocks the whole Redis
// server on a large keyspace).
func countKeys(ctx context.Context, client *redis.Client, pattern string) (int, error) {
	count := 0
	var cursor uint64
	for {
		keys, next, err := client.Scan(ctx, cursor, pattern, 1000).Result()
		if err != nil {
			return 0, err
		}
		count += len(keys)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return count, nil
}

// deleteKeysMatching deletes every key matching pattern, scanning and deleting in batches rather
// than loading the whole match set into memory at once.
func deleteKeysMatching(ctx context.Context, client *redis.Client, pattern string) error {
	var cursor uint64
	for {
		keys, next, err := client.Scan(ctx, cursor, pattern, 1000).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return nil
}
