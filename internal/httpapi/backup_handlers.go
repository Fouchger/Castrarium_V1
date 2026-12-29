package httpapi

import (
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/go-chi/chi/v5"
)

// The routes follow Radarr's /api/v3/system/backup. A backup's ID is
// "<type>/<name>", so it takes two path segments.

func backupID(r *http.Request) string {
	return chi.URLParam(r, "type") + "/" + chi.URLParam(r, "name")
}

func backupError(w http.ResponseWriter, err error) {
	if errors.Is(err, backup.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Backup not found")
		return
	}
	applog.Errorf("Backup", "%v", err)
	writeError(w, http.StatusInternalServerError, err.Error())
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Backups.List()
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	made, err := s.Backups.Create(r.Context(), backup.Manual)
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, made)
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	path, err := s.Backups.Path(backupID(r))
	if err != nil {
		backupError(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+chi.URLParam(r, "name")+`"`)
	http.ServeFile(w, r, path)
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	if err := s.Backups.Delete(backupID(r)); err != nil {
		backupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	path, err := s.Backups.Path(backupID(r))
	if err != nil {
		backupError(w, err)
		return
	}
	if err := s.Backups.Restore(r.Context(), path); err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"restartRequired": true})
	// The restart policy in the compose files starts the app again, on the
	// restored data. The delay lets this response reach the browser.
	time.AfterFunc(time.Second, func() {
		applog.Infof("Backup", "restored; restarting")
		os.Exit(0)
	})
}
