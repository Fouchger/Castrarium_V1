package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNetworkSettingsHandler_Get(t *testing.T) {
	handler := &NetworkSettingsHandler{HTTPAddr: ":6949", AppURL: "https://castrarium.example"}
	req := httptest.NewRequest(http.MethodGet, "/settings/network", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var info NetworkSettingsInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if info.HTTPAddr != ":6949" {
		t.Errorf("HTTPAddr = %q, want :6949", info.HTTPAddr)
	}
	if info.AppURL != "https://castrarium.example" {
		t.Errorf("AppURL = %q, want https://castrarium.example", info.AppURL)
	}
}
