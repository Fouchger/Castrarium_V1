// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/settings/index.ts's MainSettings get/set (HTTP surface shape adapted; the real
// routes live in server/routes/settings/index.ts, not read line-by-line -- this mirrors the
// GET/PUT-a-settings-object shape upstream uses throughout that file), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"encoding/json"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
)

// GeneralSettingsHandler exposes #49's settings subsystem over HTTP. Both methods must be
// registered wrapped in RequirePermission(..., auth.PermissionManageSettings) -- it never
// checks that itself.
type GeneralSettingsHandler struct {
	Settings *db.GeneralSettingsRepository
}

// Get handles GET /settings/general.
func (h *GeneralSettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// Update handles PUT /settings/general.
func (h *GeneralSettingsHandler) Update(w http.ResponseWriter, r *http.Request) {
	var settings db.GeneralSettings
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// #152: mirrors upstream's own atLeastOneAuth check -- never let an admin save a state with
	// every sign-in method disabled at once. Jellyfin's own login path is independent of both
	// these flags (see GeneralSettings' own doc comment), so this is stricter than strictly
	// necessary for an instance that's moved entirely to Jellyfin -- a deliberate, disclosed
	// simplification matching upstream's own single-media-server-type posture, not a bug.
	if !settings.LocalLogin && !settings.PlexLogin {
		writeJSONError(w, http.StatusBadRequest, "at least one of local or Plex sign-in must stay enabled")
		return
	}

	updated, err := h.Settings.UpdateGeneralSettings(r.Context(), settings)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
