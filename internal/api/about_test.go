package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeAboutMediaCounter struct{ count int }

func (f fakeAboutMediaCounter) CountMedia(ctx context.Context) (int, error) { return f.count, nil }

type fakeAboutRequestCounter struct{ count int }

func (f fakeAboutRequestCounter) CountMediaRequests(ctx context.Context) (int, error) {
	return f.count, nil
}

func TestAboutHandler_Get(t *testing.T) {
	handler := &AboutHandler{Version: "1.2.3", Media: fakeAboutMediaCounter{count: 42}, Reqs: fakeAboutRequestCounter{count: 7}}
	req := httptest.NewRequest(http.MethodGet, "/settings/about", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var info AboutInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if info.Version != "1.2.3" {
		t.Errorf("Version = %q, want 1.2.3", info.Version)
	}
	if info.GoVersion == "" {
		t.Error("GoVersion is empty, want runtime.Version()")
	}
	if info.RepoURL == "" || info.LicenseURL == "" {
		t.Errorf("RepoURL/LicenseURL = %q/%q, want both set", info.RepoURL, info.LicenseURL)
	}
	if info.TotalMediaItems != 42 {
		t.Errorf("TotalMediaItems = %d, want 42", info.TotalMediaItems)
	}
	if info.TotalRequests != 7 {
		t.Errorf("TotalRequests = %d, want 7", info.TotalRequests)
	}
}
