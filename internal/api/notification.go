// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/routes/settings/notifications.ts (HTTP surface shape adapted, not transliterated),
// commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// NotificationAgentHandler exposes #50's per-agent settings over HTTP. Every method must be
// registered wrapped in RequirePermission(..., auth.PermissionManageSettings) -- it never
// checks that itself.
type NotificationAgentHandler struct {
	Agents   *db.NotificationAgentRepository
	Notifier *notifications.Manager
}

// Get handles GET /settings/notifications/{type}.
func (h *NotificationAgentHandler) Get(w http.ResponseWriter, r *http.Request) {
	agentType := db.NotificationAgentType(r.PathValue("type"))
	cfg, err := h.Agents.GetByType(r.Context(), agentType)
	switch {
	case errors.Is(err, db.ErrNotificationAgentNotFound):
		writeJSON(w, http.StatusOK, db.NotificationAgentConfig{Type: agentType, Options: map[string]string{}})
	case err != nil:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	default:
		writeJSON(w, http.StatusOK, cfg)
	}
}

type updateNotificationAgentRequest struct {
	Enabled bool              `json:"enabled"`
	Options map[string]string `json:"options"`
}

// Update handles PUT /settings/notifications/{type}.
func (h *NotificationAgentHandler) Update(w http.ResponseWriter, r *http.Request) {
	agentType := db.NotificationAgentType(r.PathValue("type"))

	var req updateNotificationAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updated, err := h.Agents.Upsert(r.Context(), db.NotificationAgentConfig{Type: agentType, Enabled: req.Enabled, Options: req.Options})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// Test handles POST /settings/notifications/{type}/test -- sends a single test notification
// through the given (not-necessarily-saved) options, the same test-before-save posture
// #43's Radarr/Sonarr test-connection endpoints already have.
func (h *NotificationAgentHandler) Test(w http.ResponseWriter, r *http.Request) {
	agentType := db.NotificationAgentType(r.PathValue("type"))

	var req updateNotificationAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.Notifier.SendTest(r.Context(), db.NotificationAgentConfig{Type: agentType, Options: req.Options})
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
