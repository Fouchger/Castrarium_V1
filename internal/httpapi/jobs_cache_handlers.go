package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/jobs"
	"github.com/go-chi/chi/v5"
)

// handleGetJobs implements GET /api/v1/settings/jobs: every registered
// scheduled job's current status, for Settings > Jobs & Cache's Jobs table.
func (s *Server) handleGetJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, jobs.List())
}

// handleRunJob implements POST /api/v1/settings/jobs/{jobId}/run: the Jobs
// table's "Run Now" button.
func (s *Server) handleRunJob(w http.ResponseWriter, r *http.Request) {
	job := jobs.ByID(chi.URLParam(r, "jobId"))
	if job == nil {
		writeError(w, http.StatusNotFound, "Unknown job.")
		return
	}
	job.RunNow()
	writeJSON(w, http.StatusOK, job.Status())
}

// handleSetJobSchedule implements POST /api/v1/settings/jobs/{jobId}/schedule,
// Seerr's route: {"schedule": "0 */5 * * * *"}. An empty schedule returns the
// job to its built-in interval.
func (s *Server) handleSetJobSchedule(w http.ResponseWriter, r *http.Request) {
	job := jobs.ByID(chi.URLParam(r, "jobId"))
	if job == nil {
		writeError(w, http.StatusNotFound, "Unknown job.")
		return
	}
	var body struct {
		Schedule string `json:"schedule"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body.")
		return
	}
	if err := job.SetSchedule(r.Context(), body.Schedule); errors.Is(err, jobs.ErrBadSchedule) {
		writeError(w, http.StatusBadRequest, "Invalid schedule: use six cron fields, at most once a minute.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to save the schedule.")
		return
	}
	writeJSON(w, http.StatusOK, job.Status())
}

// handleGetCaches implements GET /api/v1/settings/cache: every registered
// cache's current hit/miss/key-count stats, for Settings > Jobs & Cache's
// Cache table.
func (s *Server) handleGetCaches(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, cache.List())
}

// handleFlushCache implements POST /api/v1/settings/cache/{cacheName}/flush:
// the Cache table's "Flush Cache" button.
func (s *Server) handleFlushCache(w http.ResponseWriter, r *http.Request) {
	c := cache.ByID(chi.URLParam(r, "cacheId"))
	if c == nil {
		writeError(w, http.StatusNotFound, "Unknown cache.")
		return
	}
	c.Flush()
	writeJSON(w, http.StatusOK, c.Stats())
}
