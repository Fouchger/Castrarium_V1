package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAboutHandler_Get(t *testing.T) {
	handler := &AboutHandler{Version: "1.2.3"}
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
}
