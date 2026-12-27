// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/MediaFiles/DiskScanService.cs and
// MediaFileTableCleanupService.cs. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.

package httpapi

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaimport"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/jackc/pgx/v5/pgxpool"
)

type diskScanResult struct {
	Scanned int `json:"scanned"`
	Found   int `json:"found"`
	Missing int `json:"missing"`
}

type diskState int

const (
	diskUnknown diskState = iota // leave the library entry as it is
	diskHasFile
	diskNoFile
)

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// inspectMovieFolder reports what is on disk for a movie. recorded says
// whether folder is known to be the movie's, rather than guessed from its
// title. Radarr's failsafe applies: with the root folder missing or empty
// (an unmounted drive), nothing is concluded.
func inspectMovieFolder(root, folder string, recorded bool) (diskState, string) {
	if !isDir(folder) {
		entries, err := os.ReadDir(root)
		if !recorded || err != nil || len(entries) == 0 {
			return diskUnknown, ""
		}
		return diskNoFile, ""
	}
	if file := findMovieFile(folder); file != "" {
		return diskHasFile, file
	}
	if _, err := os.ReadDir(folder); err != nil {
		return diskUnknown, ""
	}
	return diskNoFile, ""
}

// ScanMovieDisk re-checks every library movie's files, Radarr's RescanMovie.
func ScanMovieDisk(ctx context.Context, pool *pgxpool.Pool) (diskScanResult, error) {
	var result diskScanResult
	movies, err := db.ListMovieLibrary(ctx, pool)
	if err != nil {
		return result, err
	}
	for _, m := range movies {
		if err := scanMovie(ctx, pool, m, &result); err != nil {
			return result, err
		}
	}
	applog.Infof("DiskScan", "checked %d movies: %d files found, %d missing", result.Scanned, result.Found, result.Missing)
	return result, nil
}

// setMovieFileSize records the size of a movie's file.
func setMovieFileSize(ctx context.Context, pool *pgxpool.Pool, id int, file string) error {
	info, err := os.Stat(file)
	if err != nil || info.IsDir() {
		return nil
	}
	return db.SetMovieFileSize(ctx, pool, id, info.Size())
}

// scanMovie re-checks one movie's files.
func scanMovie(ctx context.Context, pool *pgxpool.Pool, m models.MovieLibraryEntry, result *diskScanResult) error {
	if m.RootFolder == "" {
		return nil
	}
	folder := m.FolderPath
	if folder == "" {
		folder = mediaimport.MovieFolder(m.RootFolder, m.Title, m.Year)
	}
	state, file := inspectMovieFolder(m.RootFolder, folder, m.FolderPath != "")
	if state == diskUnknown {
		return nil
	}
	result.Scanned++
	if m.FolderPath == "" {
		if err := db.SetMovieFolderPath(ctx, pool, m.ID, folder); err != nil {
			return err
		}
	}
	if state == diskHasFile {
		if err := setMovieFileSize(ctx, pool, m.ID, file); err != nil {
			return err
		}
	}
	switch {
	case state == diskHasFile && !m.HasFile:
		if err := db.MarkMovieImported(ctx, pool, m.ID, models.ParseQuality(filepath.Base(file))); err != nil {
			return err
		}
		plexsync.CompleteAndNotify(ctx, pool, "movie", m.TmdbID, false)
		result.Found++
	case state == diskNoFile && m.HasFile:
		applog.Infof("DiskScan", "%q has no file in %s any more", m.Title, folder)
		if err := db.MarkMovieFileMissing(ctx, pool, m.ID); err != nil {
			return err
		}
		result.Missing++
	}
	return nil
}

// handleScanMovieDisk implements POST /api/v1/libraryimport/rescan.
func (s *Server) handleScanMovieDisk(w http.ResponseWriter, r *http.Request) {
	result, err := ScanMovieDisk(r.Context(), s.DB)
	if err != nil {
		applog.Warnf("DiskScan", "scan failed: %v", err)
		writeError(w, http.StatusInternalServerError, "Unable to scan the movie library.")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
