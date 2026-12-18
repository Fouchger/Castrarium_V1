// Original Castrarium work -- not a port. #199's Settings -> Backup: full PostgreSQL dump/
// restore via internal/backup, which actually runs pg_dump/pg_restore; this file is just the
// HTTP surface (list/create/download/delete/restore/restore-from-upload), plus the one step
// internal/backup deliberately has no dependency for: running db.Migrate() immediately after a
// successful restore, so an older backup is carried forward to whatever migrations the
// currently-running binary has (#199's own "migrate to latest on recovery" requirement).
package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/backup"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

// maxUploadBytes bounds a restore-from-upload request body -- AGENTS.md's "validate input at
// boundaries" rule. 500MB is generous for a single Castrarium database's pg_dump custom-format
// archive while still bounding the request.
const maxUploadBytes = 500 << 20

// BackupHandler exposes #199's Settings -> Backup over HTTP. Every method must be registered
// wrapped in RequirePermission(..., auth.PermissionManageSettings), same as every other
// /settings/* route -- it never checks that itself.
type BackupHandler struct {
	Backups *backup.Service
	// Pool is used only for the post-restore db.Migrate() call below -- internal/backup itself
	// has no internal/db dependency, keeping its only external dependency the pg_restore binary.
	Pool *pgxpool.Pool
}

// List handles GET /settings/backup.
func (h *BackupHandler) List(w http.ResponseWriter, r *http.Request) {
	infos, err := h.Backups.List()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "listing backups")
		return
	}
	writeJSON(w, http.StatusOK, infos)
}

// Create handles POST /settings/backup ("Backup Now").
func (h *BackupHandler) Create(w http.ResponseWriter, r *http.Request) {
	info, err := h.Backups.Create(r.Context())
	if err != nil {
		writeBackupError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

// Download handles GET /settings/backup/{filename}/download.
func (h *BackupHandler) Download(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	path, err := h.Backups.Path(filename)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid backup filename")
		return
	}

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSONError(w, http.StatusNotFound, "backup not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "opening backup")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = io.Copy(w, f)
}

// Delete handles DELETE /settings/backup/{filename}.
func (h *BackupHandler) Delete(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if err := h.Backups.Delete(filename); err != nil {
		if errors.Is(err, backup.ErrInvalidFilename) {
			writeJSONError(w, http.StatusBadRequest, "invalid backup filename")
			return
		}
		if os.IsNotExist(err) {
			writeJSONError(w, http.StatusNotFound, "backup not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "deleting backup")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Restore handles POST /settings/backup/{filename}/restore -- restores an already-listed backup.
func (h *BackupHandler) Restore(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	path, err := h.Backups.Path(filename)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid backup filename")
		return
	}
	h.restoreFrom(w, r, path)
}

// RestoreUpload handles POST /settings/backup/upload -- the disaster-recovery path: restore
// directly from an admin-uploaded file rather than one already in the instance's own backup
// directory (e.g. rebuilding a fresh instance from a previously downloaded archive). The upload
// is validated and saved as a regular backup first (unifying both restore paths into one), then
// restored exactly like Restore above.
func (h *BackupHandler) RestoreUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid upload (file too large or malformed)")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "no file provided")
		return
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "reading uploaded file")
		return
	}

	info, err := h.Backups.SaveUpload(content)
	if err != nil {
		if errors.Is(err, backup.ErrNotACustomFormatDump) {
			writeJSONError(w, http.StatusBadRequest, "uploaded file is not a valid pg_dump custom-format archive")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "saving uploaded backup")
		return
	}

	path, err := h.Backups.Path(info.Filename)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "locating saved upload")
		return
	}
	h.restoreFrom(w, r, path)
}

// restoreFrom runs pg_restore against path, then immediately runs the existing migration runner
// so an older backup is carried forward to whatever the currently-running binary expects.
// Deliberately does NOT attempt to keep the app's own connection pool/running state consistent
// afterward -- pg_restore --clean drops and recreates every table while the pool may be
// mid-request; per #199's own acceptance criteria, a restart is required next, and this response
// says so plainly rather than the app trying to limp on with a schema that changed out from
// under it live.
func (h *BackupHandler) restoreFrom(w http.ResponseWriter, r *http.Request, path string) {
	if err := h.Backups.Restore(r.Context(), path); err != nil {
		writeBackupError(w, err)
		return
	}

	if err := db.Migrate(r.Context(), h.Pool, migrations.FS); err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("restore succeeded but migrating the restored schema failed: %v -- do not restart until this is resolved", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"restartRequired": true,
		"message":         "Restore complete. Castrarium must be restarted now to pick up the restored database consistently.",
	})
}

func writeBackupError(w http.ResponseWriter, err error) {
	if errors.Is(err, backup.ErrToolNotFound) {
		writeJSONError(w, http.StatusServiceUnavailable, "pg_dump/pg_restore not available in this environment")
		return
	}
	// Matches this codebase's existing convention for surfacing an external command/connection
	// failure to an already-authenticated admin (see e.g. MediaServerHandler's own test-
	// connection responses) -- pg_dump/pg_restore's own error output doesn't echo back the
	// connection string/password, only server-side diagnostic text.
	writeJSONError(w, http.StatusInternalServerError, err.Error())
}
