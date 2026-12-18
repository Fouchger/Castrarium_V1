package api

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
)

// PublicConfigInfo is the small subset of GeneralSettings every authenticated user (not just an
// admin) legitimately needs client-side -- today, just whether the per-season request picker
// should render at all (#143). Never add a field here that an ordinary user shouldn't see; the
// full settings object stays behind PermissionManageSettings on GET/PUT /settings/general.
type PublicConfigInfo struct {
	PartialRequestsEnabled bool `json:"partialRequestsEnabled"`
	// EnableSpecialEpisodes (matching Seerr's own TvRequestModal filter) decides whether the
	// season-request table includes season 0 ("Specials") at all.
	EnableSpecialEpisodes bool `json:"enableSpecialEpisodes"`
}

// PublicConfigHandler exposes the few GeneralSettings fields every signed-in user needs, without
// requiring PermissionManageSettings.
type PublicConfigHandler struct {
	Settings *db.GeneralSettingsRepository
}

// Get handles GET /config, wrapped in RequireAuth only (no permission requirement).
func (h *PublicConfigHandler) Get(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "loading settings")
		return
	}
	writeJSON(w, http.StatusOK, PublicConfigInfo{
		PartialRequestsEnabled: settings.PartialRequestsEnabled,
		EnableSpecialEpisodes:  settings.EnableSpecialEpisodes,
	})
}
