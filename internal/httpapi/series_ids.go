package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// setSeriesExternalIDs stores the ids the metadata gives for a series and sets them on it.
//
// The folder of a series which was not imported from disk is worked out from the naming format each time, so a format
// naming {TvdbId} or {ImdbId} would give another folder once they are known. A series which was already in the library
// keeps the folder it has, as Sonarr keeps the path it gave a series when it was added. A series being added now has no
// folder to keep.
func setSeriesExternalIDs(ctx context.Context, pool *pgxpool.Pool, series *models.SeriesLibraryEntry, tvdbID int, imdbID string, isNew bool) {
	before := seriesDir(*series)
	updated := *series
	if tvdbID != 0 {
		updated.TvdbID = tvdbID
	}
	if imdbID != "" {
		updated.ImdbID = imdbID
	}
	pin := ""
	if !isNew && updated.FolderPath == "" && seriesDir(updated) != before && mayHaveFolder(updated.RootFolder, before) {
		pin, updated.FolderPath = before, before
	}
	if err := db.SetSeriesExternalIDs(ctx, pool, series.ID, tvdbID, imdbID, pin); err != nil {
		applog.Warnf("Series", "storing the ids of series %d: %v", series.ID, err)
		return
	}
	*series = updated
}

// mayHaveFolder is false only when it is certain dir is not there. A drive which is not mounted leaves its mount point
// missing, unreadable or empty, and none of those say anything about the folder.
func mayHaveFolder(root, dir string) bool {
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		return true
	}
	entries, err := os.ReadDir(root)
	return err != nil || len(entries) == 0
}
