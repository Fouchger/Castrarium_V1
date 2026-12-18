package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

// fakeServerHostPort splits an httptest.Server's URL into the hostname/port
// testConnectionRequest expects -- it builds its own base URL from those fields separately, not
// from a single URL string.
func fakeServerHostPort(t *testing.T, serverURL string) (string, int) {
	t.Helper()
	u, err := url.Parse(serverURL)
	if err != nil {
		t.Fatalf("parsing fake server URL: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parsing fake server port: %v", err)
	}
	return u.Hostname(), port
}

func fakeRadarrServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/system/status":
			_, _ = w.Write([]byte(`{"version":"5.0.0"}`))
		case "/api/v3/qualityProfile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"HD-1080p"},{"id":2,"name":"Ultra-HD"}]`))
		case "/api/v3/rootfolder":
			_, _ = w.Write([]byte(`[{"id":1,"path":"/movies"}]`))
		case "/api/v3/tag":
			_, _ = w.Write([]byte(`[{"id":5,"label":"4k"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMediaServerHandler_TestRadarrConnection_Success(t *testing.T) {
	srv := fakeRadarrServer(t)
	host, port := fakeServerHostPort(t, srv.URL)
	h := &MediaServerHandler{}

	body, _ := json.Marshal(map[string]any{"hostname": host, "port": port, "apiKey": "test-key"})
	req := httptest.NewRequest(http.MethodPost, "/settings/radarr/test", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.TestRadarrConnection(rec, req)

	var got radarrTestConnectionResult
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !got.OK {
		t.Fatalf("OK = false, error = %q", got.Error)
	}
	if len(got.Profiles) != 2 || got.Profiles[0].Name != "HD-1080p" {
		t.Errorf("Profiles = %+v", got.Profiles)
	}
	if len(got.RootFolders) != 1 || got.RootFolders[0].Path != "/movies" {
		t.Errorf("RootFolders = %+v", got.RootFolders)
	}
	if len(got.Tags) != 1 || got.Tags[0].Label != "4k" {
		t.Errorf("Tags = %+v", got.Tags)
	}
}

func fakeSonarrServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/system/status":
			_, _ = w.Write([]byte(`{"version":"4.0.0"}`))
		case "/api/v3/qualityProfile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"HD-1080p"}]`))
		case "/api/v3/languageprofile":
			_, _ = w.Write([]byte(`[{"id":1,"name":"English"}]`))
		case "/api/v3/rootfolder":
			_, _ = w.Write([]byte(`[{"id":1,"path":"/tv"}]`))
		case "/api/v3/tag":
			_, _ = w.Write([]byte(`[{"id":7,"label":"anime"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMediaServerHandler_TestSonarrConnection_Success(t *testing.T) {
	srv := fakeSonarrServer(t)
	host, port := fakeServerHostPort(t, srv.URL)
	h := &MediaServerHandler{}

	body, _ := json.Marshal(map[string]any{"hostname": host, "port": port, "apiKey": "test-key"})
	req := httptest.NewRequest(http.MethodPost, "/settings/sonarr/test", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.TestSonarrConnection(rec, req)

	var got sonarrTestConnectionResult
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if !got.OK {
		t.Fatalf("OK = false, error = %q", got.Error)
	}
	if len(got.Profiles) != 1 || got.Profiles[0].Name != "HD-1080p" {
		t.Errorf("Profiles = %+v", got.Profiles)
	}
	if len(got.LanguageProfiles) != 1 || got.LanguageProfiles[0].Name != "English" {
		t.Errorf("LanguageProfiles = %+v", got.LanguageProfiles)
	}
	if len(got.RootFolders) != 1 || got.RootFolders[0].Path != "/tv" {
		t.Errorf("RootFolders = %+v", got.RootFolders)
	}
	if len(got.Tags) != 1 || got.Tags[0].Label != "anime" {
		t.Errorf("Tags = %+v", got.Tags)
	}
}

func TestMediaServerHandler_TestRadarrConnection_UnreachableReturnsOKFalse(t *testing.T) {
	h := &MediaServerHandler{}
	body, _ := json.Marshal(map[string]any{"hostname": "127.0.0.1", "port": 1, "apiKey": "test-key"})
	req := httptest.NewRequest(http.MethodPost, "/settings/radarr/test", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.TestRadarrConnection(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (errors are reported in the body, not the status)", rec.Code)
	}
	var got radarrTestConnectionResult
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if got.OK {
		t.Error("OK = true, want false for an unreachable server")
	}
	if got.Error == "" {
		t.Error("Error is empty, want a reason")
	}
}
