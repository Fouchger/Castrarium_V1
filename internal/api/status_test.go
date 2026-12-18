package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func fakeGitHubServer(t *testing.T, tagName string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: tagName,
			HTMLURL: "https://github.com/Fouchger/Castrarium/releases/tag/" + tagName,
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestStatusHandler_checkForUpdate_NewerReleaseAvailable(t *testing.T) {
	srv := fakeGitHubServer(t, "v0.2.0")
	h := &StatusHandler{Version: "0.1.6", LatestReleaseURL: srv.URL}

	info, err := h.checkForUpdate(t.Context())
	if err != nil {
		t.Fatalf("checkForUpdate() returned error: %v", err)
	}
	if !info.UpdateAvailable {
		t.Error("UpdateAvailable = false, want true (0.1.6 running, 0.2.0 released)")
	}
	if info.LatestVersion != "0.2.0" {
		t.Errorf("LatestVersion = %q, want 0.2.0 (leading v stripped)", info.LatestVersion)
	}
	if info.ReleaseURL == "" {
		t.Error("ReleaseURL is empty, want the release's html_url")
	}
}

func TestStatusHandler_checkForUpdate_AlreadyOnLatest(t *testing.T) {
	srv := fakeGitHubServer(t, "v0.1.6")
	h := &StatusHandler{Version: "0.1.6", LatestReleaseURL: srv.URL}

	info, err := h.checkForUpdate(t.Context())
	if err != nil {
		t.Fatalf("checkForUpdate() returned error: %v", err)
	}
	if info.UpdateAvailable {
		t.Error("UpdateAvailable = true, want false (already running the latest tag)")
	}
}

func TestStatusHandler_checkForUpdate_VPrefixedRunningVersionMatchesLatest(t *testing.T) {
	// #261: a tagged image build's Version carries a "v" prefix (set from github.ref_name), e.g.
	// "v0.1.7" -- comparing it as-is against the already-stripped release tag always disagreed,
	// so a tagged release permanently reported itself as out of date.
	srv := fakeGitHubServer(t, "v0.1.7")
	h := &StatusHandler{Version: "v0.1.7", LatestReleaseURL: srv.URL}

	info, err := h.checkForUpdate(t.Context())
	if err != nil {
		t.Fatalf("checkForUpdate() returned error: %v", err)
	}
	if info.UpdateAvailable {
		t.Error("UpdateAvailable = true, want false (v0.1.7 running, v0.1.7 released -- same version)")
	}
}

func TestStatusHandler_checkForUpdate_DevBuildNeverFlagsUpdateAvailable(t *testing.T) {
	srv := fakeGitHubServer(t, "v0.1.6")
	h := &StatusHandler{Version: "dev", LatestReleaseURL: srv.URL}

	info, err := h.checkForUpdate(t.Context())
	if err != nil {
		t.Fatalf("checkForUpdate() returned error: %v", err)
	}
	if info.UpdateAvailable {
		t.Error("UpdateAvailable = true, want false for an unversioned dev build")
	}
}

func TestStatusHandler_checkForUpdate_CachesResult(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(githubRelease{TagName: "v0.1.6"})
	}))
	t.Cleanup(srv.Close)

	h := &StatusHandler{Version: "0.1.6", LatestReleaseURL: srv.URL}

	if _, err := h.checkForUpdate(t.Context()); err != nil {
		t.Fatalf("first checkForUpdate() returned error: %v", err)
	}
	if _, err := h.checkForUpdate(t.Context()); err != nil {
		t.Fatalf("second checkForUpdate() returned error: %v", err)
	}
	if calls != 1 {
		t.Errorf("github called %d times, want 1 (second call should hit the cache)", calls)
	}
}

func TestStatusHandler_checkForUpdate_GitHubErrorIsReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	h := &StatusHandler{Version: "0.1.6", LatestReleaseURL: srv.URL}

	if _, err := h.checkForUpdate(t.Context()); err == nil {
		t.Error("checkForUpdate() returned nil error, want one for a non-2xx GitHub response")
	}
}

func TestStatusHandler_httpClient_HasATimeoutByDefault(t *testing.T) {
	h := &StatusHandler{}
	if h.httpClient().Timeout == 0 {
		t.Error("default httpClient() has no timeout (AGENTS.md: set timeouts on every external call)")
	}
	if h.httpClient().Timeout != 5*time.Second {
		t.Errorf("default httpClient() timeout = %v, want 5s", h.httpClient().Timeout)
	}
}
