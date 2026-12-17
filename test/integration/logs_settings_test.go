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
)

func TestLogsSettingsHandler_Get(t *testing.T) {
	store := newLogStoreTestDeps(t, 100)
	ctx := context.Background()
	for _, e := range []cache.LogEntry{
		{Timestamp: time.Now(), Level: "info", Message: "normal operation"},
		{Timestamp: time.Now(), Level: "error", Message: "something broke"},
	} {
		if err := store.Append(ctx, e); err != nil {
			t.Fatalf("Append() returned error: %v", err)
		}
	}

	handler := &api.LogsSettingsHandler{Logs: store}
	req := httptest.NewRequest(http.MethodGet, "/settings/logs?filter=error", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var result api.LogsResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if result.PageInfo.Results != 1 || len(result.Results) != 1 {
		t.Fatalf("result = %+v, want exactly the one error-level entry", result)
	}
	if result.Results[0].Message != "something broke" {
		t.Errorf("Message = %q, want %q", result.Results[0].Message, "something broke")
	}
}
