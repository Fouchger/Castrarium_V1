package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/auth"
)

func TestPlexSettingsHandler_Get_NotConfigured(t *testing.T) {
	handler := &PlexSettingsHandler{}
	req := httptest.NewRequest(http.MethodGet, "/settings/plex", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	var info PlexSettingsInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if info.Configured {
		t.Errorf("Configured = true, want false (no client)")
	}
	if info.Reachable {
		t.Errorf("Reachable = true, want false")
	}
}

func TestPlexSettingsHandler_Get_ReachableReturnsLibraries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[
			{"key":"1","title":"Movies","type":"movie","agent":"tv.plex.agents.movie"}
		]}}`))
	}))
	defer srv.Close()

	handler := &PlexSettingsHandler{Client: auth.NewPlexServerClient(srv.URL, "server-token")}
	req := httptest.NewRequest(http.MethodGet, "/settings/plex", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	var info PlexSettingsInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !info.Configured || !info.Reachable {
		t.Fatalf("Configured/Reachable = %v/%v, want true/true", info.Configured, info.Reachable)
	}
	if len(info.Libraries) != 1 || info.Libraries[0].Title != "Movies" {
		t.Errorf("Libraries = %+v, want one library named Movies", info.Libraries)
	}
}

func TestPlexSettingsHandler_Get_UnreachableReportsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	handler := &PlexSettingsHandler{Client: auth.NewPlexServerClient(srv.URL, "wrong-token")}
	req := httptest.NewRequest(http.MethodGet, "/settings/plex", nil)
	rec := httptest.NewRecorder()

	handler.Get(rec, req)

	var info PlexSettingsInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !info.Configured {
		t.Errorf("Configured = false, want true (client was set)")
	}
	if info.Reachable {
		t.Errorf("Reachable = true, want false")
	}
	if info.Error == "" {
		t.Errorf("Error = %q, want a non-empty reachability error", info.Error)
	}
}
