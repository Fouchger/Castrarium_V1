package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	s.restore(w, r, path)
}

// maxBackupUpload is Radarr's limit for an uploaded backup.
const maxBackupUpload = 5_000_000_000

// handleRestoreUpload restores a backup file sent as the multipart field
// "restore". The file is streamed to disk and removed afterwards.
func (s *Server) handleRestoreUpload(w http.ResponseWriter, r *http.Request) {
	// A large backup takes longer to send than the server's read timeout.
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUpload)
	parts, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "Send the backup as a multipart form")
		return
	}
	for {
		part, err := parts.NextPart()
		if err != nil {
			writeError(w, http.StatusBadRequest, "No backup file was sent")
			return
		}
		if part.FormName() != "restore" || part.FileName() == "" {
			continue
		}
		if !strings.EqualFold(filepath.Ext(part.FileName()), ".zip") {
			writeError(w, http.StatusBadRequest, "Invalid extension, a backup is a .zip file")
			return
		}
		path, err := saveUpload(part)
		if err != nil {
			backupError(w, err)
			return
		}
		defer os.Remove(path)
		s.restore(w, r, path)
		return
	}
}

func saveUpload(source io.Reader) (string, error) {
	file, err := os.CreateTemp("", "castrarium-upload-*.zip")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(file, source)
	if err = errors.Join(err, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// restartAfterRestore ends the process: the restart policy in the compose files
// starts the app again, on the restored data. Tests replace it.
var restartAfterRestore = func() {
	// The delay lets the response reach the browser.
	time.AfterFunc(time.Second, func() {
		applog.Infof("Backup", "restored; restarting")
		os.Exit(0)
	})
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request, path string) {
	if err := s.Backups.Restore(r.Context(), path); err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"restartRequired": true})
	restartAfterRestore()
}
