//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/redis/go-redis/v9"
)

func newCacheSettingsTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Del(ctx, "ratelimit:cache-settings-test").Err(); err != nil {
		t.Fatalf("clearing test key before test: %v", err)
	}
	return client
}

func TestCacheSettingsHandler_GetReportsKeyCounts(t *testing.T) {
	client := newCacheSettingsTestRedis(t)
	ctx := context.Background()
	if err := client.Set(ctx, "ratelimit:cache-settings-test", "1", time.Minute).Err(); err != nil {
		t.Fatalf("seeding test key: %v", err)
	}

	handler := &api.CacheSettingsHandler{Redis: client}
	req := httptest.NewRequest(http.MethodGet, "/settings/cache", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var info api.CacheSettingsInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !info.Reachable {
		t.Fatal("Reachable = false, want true")
	}
	var found bool
	for _, c := range info.Categories {
		if c.ID == "ratelimits" {
			found = true
			if c.KeyCount < 1 {
				t.Errorf("ratelimits KeyCount = %d, want at least 1 (the seeded test key)", c.KeyCount)
			}
		}
		if c.ID == "sessions" && c.Flushable {
			t.Error("sessions category reports Flushable = true, want false (never flushable from this tab)")
		}
	}
	if !found {
		t.Error("ratelimits category missing from response")
	}
}

func TestCacheSettingsHandler_FlushSessionsIsForbidden(t *testing.T) {
	client := newCacheSettingsTestRedis(t)
	handler := &api.CacheSettingsHandler{Redis: client}
	req := httptest.NewRequest(http.MethodPost, "/settings/cache/sessions/flush", nil)
	req.SetPathValue("id", "sessions")
	rec := httptest.NewRecorder()

	handler.Flush(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestCacheSettingsHandler_FlushRateLimitsDeletesMatchingKeys(t *testing.T) {
	client := newCacheSettingsTestRedis(t)
	ctx := context.Background()
	if err := client.Set(ctx, "ratelimit:cache-settings-test", "1", time.Minute).Err(); err != nil {
		t.Fatalf("seeding test key: %v", err)
	}

	handler := &api.CacheSettingsHandler{Redis: client}
	req := httptest.NewRequest(http.MethodPost, "/settings/cache/ratelimits/flush", nil)
	req.SetPathValue("id", "ratelimits")
	rec := httptest.NewRecorder()

	handler.Flush(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	exists, err := client.Exists(ctx, "ratelimit:cache-settings-test").Result()
	if err != nil {
		t.Fatalf("Exists() returned error: %v", err)
	}
	if exists != 0 {
		t.Error("seeded rate-limit key still exists after flush")
	}
}
