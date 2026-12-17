// Original Castrarium work -- not a port. #201's application-wide first-run setup wizard: a
// generic registration point (internal/firstrun) any domain package can contribute a step to,
// so the wizard never needs to know about Indexers/Movies/etc. directly. This file is the HTTP
// surface two routes: GET /first-run/status (any authenticated user -- the frontend shell needs
// this to decide whether to redirect at all) and POST /first-run/complete (admin-only, like
// every other /settings/*-adjacent write in this app).
package api

import (
	"net/http"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/firstrun"
)

// FirstRunStepStatus is one step as GET /first-run/status returns it.
type FirstRunStepStatus struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Completed   bool   `json:"completed"`
}

// FirstRunStatus is what GET /first-run/status returns.
type FirstRunStatus struct {
	WizardCompleted bool                 `json:"wizardCompleted"`
	Steps           []FirstRunStepStatus `json:"steps"`
}

// FirstRunHandler exposes #201's first-run wizard over HTTP.
type FirstRunHandler struct {
	Steps    *firstrun.Registry
	Settings *db.GeneralSettingsRepository
}

// Status handles GET /first-run/status.
func (h *FirstRunHandler) Status(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "loading settings")
		return
	}

	steps := h.Steps.Steps()
	statuses := make([]FirstRunStepStatus, 0, len(steps))
	for _, step := range steps {
		completed, err := step.Completed(r.Context())
		if err != nil {
			// Fail closed -- a step whose completion can't be determined is treated as not
			// done, never silently marked complete.
			completed = false
		}
		statuses = append(statuses, FirstRunStepStatus{
			ID:          step.ID,
			Title:       step.Title,
			Description: step.Description,
			Completed:   completed,
		})
	}

	writeJSON(w, http.StatusOK, FirstRunStatus{WizardCompleted: settings.FirstRunCompleted, Steps: statuses})
}

// Complete handles POST /first-run/complete -- used by both "Finish" and "Skip Setup" in the
// wizard; which one it was isn't tracked, only that the wizard won't be shown again.
func (h *FirstRunHandler) Complete(w http.ResponseWriter, r *http.Request) {
	settings, err := h.Settings.GetGeneralSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "loading settings")
		return
	}

	settings.FirstRunCompleted = true
	updated, err := h.Settings.UpdateGeneralSettings(r.Context(), *settings)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "saving settings")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
