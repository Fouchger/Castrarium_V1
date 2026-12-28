package db

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestSeriesExternalIDs(t *testing.T) {
	ctx, pool, _, _ := testDB(t)
	profile, err := DefaultQualityProfileID(ctx, pool, models.MediaSeries)
	must(t, err)
	series, err := AddSeriesToLibrary(ctx, pool, 1, "A", 2020, "", profile, "/series")
	must(t, err)

	check := func(tvdb int, imdb, folder string) {
		t.Helper()
		got, err := GetSeriesLibraryEntry(ctx, pool, series.ID)
		must(t, err)
		if got.TvdbID != tvdb || got.ImdbID != imdb || got.FolderPath != folder {
			t.Errorf("ids = %d %q %q, want %d %q %q", got.TvdbID, got.ImdbID, got.FolderPath, tvdb, imdb, folder)
		}
	}
	check(0, "", "")
	must(t, SetSeriesExternalIDs(ctx, pool, series.ID, 2, "tt0000003", "/series/A"))
	check(2, "tt0000003", "/series/A")
	// Metadata which has lost an id does not clear it, and no folder leaves the folder alone.
	must(t, SetSeriesExternalIDs(ctx, pool, series.ID, 0, "", ""))
	check(2, "tt0000003", "/series/A")
}
