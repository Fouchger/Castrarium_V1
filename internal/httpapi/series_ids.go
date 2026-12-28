package httpapi

import (
	"context"
	"os"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// setSeriesExternalIDs stores the ids the metadata gives for a series and sets them on it.
//
// The folder of a series which was not imported from disk is worked out from the naming format each time, so a format
// naming {TvdbId} or {ImdbId} would give another folder once they are known. A folder which already exists is kept, as
// Sonarr keeps the path it gave a series when it was added.
func setSeriesExternalIDs(ctx context.Context, pool *pgxpool.Pool, series *models.SeriesLibraryEntry, tvdbID int, imdbID string) {
	before := seriesDir(*series)
	updated := *series
	if tvdbID != 0 {
		updated.TvdbID = tvdbID
	}
	if imdbID != "" {
		updated.ImdbID = imdbID
	}
	pin := ""
	if updated.FolderPath == "" && seriesDir(updated) != before {
		if info, err := os.Stat(before); err == nil && info.IsDir() {
			pin, updated.FolderPath = before, before
		}
	}
	if err := db.SetSeriesExternalIDs(ctx, pool, series.ID, tvdbID, imdbID, pin); err != nil {
		applog.Warnf("Series", "storing the ids of series %d: %v", series.ID, err)
		return
	}
	*series = updated
}
