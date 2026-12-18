// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/index.ts's `GET /status` handler and
// server/interfaces/api/settingsInterfaces.ts's `StatusResponse` (both read in full this
// session; HTTP surface and comparison logic adapted, not transliterated), commit
// 62f45d2b1fd4b697697d2b0af81c4d9f548fad6d. Originally licensed under MIT.
// Ported/modified on 2026-12-17. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream distinguishes a "develop" branch build (compares commits-behind
// against its own commit log) from a tagged release build (compares against GitHub Releases);
// Castrarium only ever ships tagged releases (AGENTS.md's versioning section), so this only
// implements the tagged-release path -- no commits-behind concept. Upstream recomputes the
// check on every request; this caches the GitHub response in-process for releaseCheckTTL, since
// GitHub's unauthenticated rate limit (60 req/hour per IP) is far tighter than this endpoint's
// own expected call volume (an admin's Settings page, not a user-facing page). #200 deliberately
// does NOT implement the Servarr family's (Radarr/Sonarr/Lidarr/Prowlarr) self-update mechanism
// -- Castrarium ships as a single Docker image with no in-place update path; this is a read-only
// "is a newer version out" check, matching Seerr's own scope, not theirs.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
)

// StatusInfo is what GET /settings/status returns.
type StatusInfo struct {
	Version         string `json:"version"`
	CheckEnabled    bool   `json:"checkEnabled"`
	UpdateAvailable bool   `json:"updateAvailable"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
}

// githubRelease is the subset of GitHub's "get the latest release" response this package needs.
// https://docs.github.com/en/rest/releases/releases#get-the-latest-release
type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

const (
	defaultGitHubLatestReleaseURL = "https://api.github.com/repos/Fouchger/Castrarium/releases/latest"
	releaseCheckTTL               = time.Hour
)

// StatusHandler exposes #200's update-available check over HTTP. Must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), same as every other /settings/* route.
type StatusHandler struct {
	// Version is the running build's version -- same source as AboutHandler.Version ("dev" for a
	// plain `go build`/`go run`, see that file's own doc comment).
	Version string
	// Settings decides whether the check runs at all (GeneralSettings.VersionCheck).
	Settings *db.GeneralSettingsRepository

	// HTTPClient is overridable for tests; defaults to a client with a sane timeout (AGENTS.md:
	// "set timeouts on every external call").
	HTTPClient *http.Client
	// LatestReleaseURL is overridable for tests; defaults to the real GitHub API.
	LatestReleaseURL string

	mu         sync.Mutex
	checkedAt  time.Time
	cachedInfo StatusInfo
}

// Get handles GET /settings/status.
func (h *StatusHandler) Get(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "loading settings")
		return
	}

	if !settings.VersionCheck {
		writeJSON(w, http.StatusOK, StatusInfo{Version: h.Version, CheckEnabled: false})
		return
	}

	info, err := h.checkForUpdate(r.Context())
	if err != nil {
		// A failed GitHub check (rate-limited, offline, GitHub itself down) is not a hard error
		// for this admin-convenience endpoint -- the running version still comes back, just
		// without update-available info for now; the next call retries once the cache expires.
		writeJSON(w, http.StatusOK, StatusInfo{Version: h.Version, CheckEnabled: true})
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// checkForUpdate returns the cached result if it's younger than releaseCheckTTL, otherwise calls
// GitHub and refreshes the cache. Deliberately independent of Settings/the database, so this
// (and everything it calls) is unit-testable without Postgres -- see status_test.go.
func (h *StatusHandler) checkForUpdate(ctx context.Context) (StatusInfo, error) {
	h.mu.Lock()
	if !h.checkedAt.IsZero() && time.Since(h.checkedAt) < releaseCheckTTL {
		cached := h.cachedInfo
		h.mu.Unlock()
		return cached, nil
	}
	h.mu.Unlock()

	release, err := h.fetchLatestRelease(ctx)
	if err != nil {
		return StatusInfo{}, err
	}

	// Compare without each side's own "v" prefix -- h.Version carries one for a tagged image
	// build (CASTRARIUM_VERSION is set from github.ref_name, e.g. "v0.1.7"), but release.TagName
	// gets stripped below, so comparing them as-is always disagreed and reported every tagged
	// release as out of date (#261).
	latest := strings.TrimPrefix(release.TagName, "v")
	running := strings.TrimPrefix(h.Version, "v")
	info := StatusInfo{
		Version:         h.Version,
		CheckEnabled:    true,
		UpdateAvailable: running != "" && h.Version != "dev" && latest != "" && latest != running,
		LatestVersion:   latest,
		ReleaseURL:      release.HTMLURL,
	}

	h.mu.Lock()
	h.checkedAt = time.Now()
	h.cachedInfo = info
	h.mu.Unlock()

	return info, nil
}

func (h *StatusHandler) httpClient() *http.Client {
	if h.HTTPClient != nil {
		return h.HTTPClient
	}
	return &http.Client{Timeout: 5 * time.Second}
}

func (h *StatusHandler) latestReleaseURL() string {
	if h.LatestReleaseURL != "" {
		return h.LatestReleaseURL
	}
	return defaultGitHubLatestReleaseURL
}

func (h *StatusHandler) fetchLatestRelease(ctx context.Context) (*githubRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.latestReleaseURL(), nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := h.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling github: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github returned status %d", resp.StatusCode)
	}

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, fmt.Errorf("decoding github response: %w", err)
	}
	return &release, nil
}
