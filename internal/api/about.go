// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// src/components/Settings/SettingsAbout/index.tsx, commit
// 66153957142510de2e3a79012322ae67f95c824a (read in full this session). Originally licensed
// under MIT. Ported/modified on 2026-12-18. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications (#270): #125's own earlier doc comment on this file claimed the About tab was
// "the one tab with no upstream Seerr equivalent worth adapting" -- that was written from
// assumption, not from actually reading Seerr's real About tab, and was wrong: Seerr's own
// totalMediaItems/totalRequests stats and its "Getting Support" links section are both adapted
// here. Not adapted, a deliberate architectural-mismatch departure, not a silent drop: Seerr's
// appDataPath (a JSON-file-config Node app's data directory; Castrarium's settings live in
// Postgres, with no single equivalent "data directory" -- the closest analog,
// CASTRARIUM_BACKUP_DIR, is a different concept already surfaced on the Backup tab) and tz (not
// its own field; already implicit in every timestamp Castrarium logs/displays). Getting
// Support's links point at Castrarium's own wiki/issues, not Seerr's docs/Discord/GitHub
// Discussions (AGENTS.md's trademark/branding section) -- written in this file, not copied.
// Seerr's own "Support Seerr" donation-link section is not adapted at all: Castrarium has no
// donation link of its own, and must never point at Seerr's.
package api

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
)

// AboutInfo is what GET /settings/about returns.
type AboutInfo struct {
	Version         string `json:"version"`
	GoVersion       string `json:"goVersion"`
	RepoURL         string `json:"repoUrl"`
	LicenseURL      string `json:"licenseUrl"`
	TotalMediaItems int    `json:"totalMediaItems"`
	TotalRequests   int    `json:"totalRequests"`
}

// aboutMediaCounter and aboutRequestCounter are the minimal subsets of db.MediaRepository/
// db.RequestRepository this handler needs -- small interfaces so tests don't need a real
// Postgres pool just to exercise the version/URL fields.
type aboutMediaCounter interface {
	CountMedia(ctx context.Context) (int, error)
}
type aboutRequestCounter interface {
	CountMediaRequests(ctx context.Context) (int, error)
}

// AboutHandler exposes #125's About settings tab over HTTP. Must be registered wrapped in
// RequirePermission(..., auth.PermissionManageSettings), same as every other /settings/* route
// -- it never checks that itself.
type AboutHandler struct {
	// Version is the running build's version -- cmd/castrarium's own version var, itself set at
	// build time via -ldflags (see that file's doc comment), "dev" for a plain `go build`/`go run`.
	Version string
	Media   aboutMediaCounter
	Reqs    aboutRequestCounter
}

// Get handles GET /settings/about.
func (h *AboutHandler) Get(w http.ResponseWriter, r *http.Request) {
	totalMedia, err := h.Media.CountMedia(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("counting media: %v", err))
		return
	}
	totalRequests, err := h.Reqs.CountMediaRequests(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("counting requests: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, AboutInfo{
		Version:         h.Version,
		GoVersion:       runtime.Version(),
		RepoURL:         "https://github.com/Fouchger/Castrarium",
		LicenseURL:      "https://github.com/Fouchger/Castrarium/blob/main/LICENSE",
		TotalMediaItems: totalMedia,
		TotalRequests:   totalRequests,
	})
}
