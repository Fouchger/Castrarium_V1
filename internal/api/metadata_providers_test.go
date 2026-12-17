package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMetadataProvidersHandler_Get(t *testing.T) {
	cases := []struct {
		name       string
		configured bool
	}{
		{"configured", true},
		{"not configured", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handler := &MetadataProvidersHandler{TMDBConfigured: c.configured}
			req := httptest.NewRequest(http.MethodGet, "/settings/metadata-providers", nil)
			rec := httptest.NewRecorder()

			handler.Get(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			var info MetadataProvidersInfo
			if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
				t.Fatalf("decoding response: %v", err)
			}
			if info.TMDBConfigured != c.configured {
				t.Errorf("TMDBConfigured = %v, want %v", info.TMDBConfigured, c.configured)
			}
		})
	}
}
