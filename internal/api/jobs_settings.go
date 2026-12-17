// Original Castrarium work -- not a port, though its route shape deliberately mirrors real
// Seerr's own /settings/jobs routes (server/routes/settings/index.ts, read this session at
// seerr-team/seerr commit 18a90b4ed962cc56abc9087e305da5c18a3c7275) for #133 -- see
// internal/jobs/scheduler.go's own doc comment for what's a deliberate departure, not a port.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Fouchger/Castrarium/internal/jobs"
)

// JobStatus is one job as GET /settings/jobs returns it.
type JobStatus struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	CronSchedule string     `json:"cronSchedule"`
	NextRunAt    *time.Time `json:"nextRunAt,omitempty"`
	LastRunAt    *time.Time `json:"lastRunAt,omitempty"`
	LastRunError string     `json:"lastRunError,omitempty"`
	Running      bool       `json:"running"`
	Cancellable  bool       `json:"cancellable"`
}

type rescheduleRequest struct {
	Schedule string `json:"schedule"`
}

// JobsSettingsHandler exposes #133's Jobs settings tab over HTTP. Every route here must be
// registered wrapped in RequirePermission(..., auth.PermissionManageSettings), same as every
// other /settings/* route -- it never checks that itself.
type JobsSettingsHandler struct {
	Scheduler *jobs.Scheduler
}

// List handles GET /settings/jobs.
func (h *JobsSettingsHandler) List(w http.ResponseWriter, r *http.Request) {
	statuses, err := h.Scheduler.List(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "listing jobs")
		return
	}
	writeJSON(w, http.StatusOK, toJobStatuses(statuses))
}

// Run handles POST /settings/jobs/{id}/run.
func (h *JobsSettingsHandler) Run(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.Scheduler.RunNow(id); err != nil {
		writeJobError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// Cancel handles POST /settings/jobs/{id}/cancel.
func (h *JobsSettingsHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.Scheduler.Cancel(id); err != nil {
		writeJobError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Reschedule handles POST /settings/jobs/{id}/schedule.
func (h *JobsSettingsHandler) Reschedule(w http.ResponseWriter, r *http.Request) {
	var body rescheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	id := r.PathValue("id")
	if err := h.Scheduler.Reschedule(r.Context(), id, body.Schedule); err != nil {
		if errors.Is(err, jobs.ErrJobNotFound) {
			writeJSONError(w, http.StatusNotFound, "job not found")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJobError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jobs.ErrJobNotFound):
		writeJSONError(w, http.StatusNotFound, "job not found")
	case errors.Is(err, jobs.ErrNotCancellable):
		writeJSONError(w, http.StatusConflict, "job is not running or does not support cancellation")
	default:
		writeJSONError(w, http.StatusInternalServerError, "job action failed")
	}
}

func toJobStatuses(statuses []jobs.Status) []JobStatus {
	out := make([]JobStatus, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, JobStatus{
			ID:           s.ID,
			Name:         s.Name,
			CronSchedule: s.CronSchedule,
			NextRunAt:    s.NextRunAt,
			LastRunAt:    s.LastRunAt,
			LastRunError: s.LastRunError,
			Running:      s.Running,
			Cancellable:  s.Cancellable,
		})
	}
	return out
}
