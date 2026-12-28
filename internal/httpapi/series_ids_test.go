package httpapi

import (
	"context"
	"os"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

func TestNamingSeriesCarriesExternalIDs(t *testing.T) {
	got := namingSeries(models.SeriesLibraryEntry{Title: "A", Year: 2020, TmdbID: 1, TvdbID: 2, ImdbID: "tt0000003"})
	if got.TmdbID != 1 || got.TvdbID != 2 || got.ImdbID != "tt0000003" {
		t.Errorf("naming series = %+v", got)
	}
}

// A folder format which names an id must not move a series away from the folder it already has.
func TestSeriesKeepsItsFolderWhenIDsArrive(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	previous := naming.Current()
	t.Cleanup(func() { naming.Set(previous) })
	config := previous
	config.SeriesFolderFormat = "{Series Title} {tvdb-{TvdbId}}"
	naming.Set(config)

	profile, err := db.DefaultQualityProfileID(ctx, s.DB, models.MediaSeries)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	add := func(tmdbID int, title string, onDisk bool) (models.SeriesLibraryEntry, string) {
		t.Helper()
		series, err := db.AddSeriesToLibrary(ctx, s.DB, tmdbID, title, 2020, "", profile, root)
		if err != nil {
			t.Fatal(err)
		}
		dir := seriesDir(series)
		if onDisk {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		setSeriesExternalIDs(ctx, s.DB, &series, 42, "tt0000042")
		stored, err := db.GetSeriesLibraryEntry(ctx, s.DB, series.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.TvdbID != 42 || series.TvdbID != 42 || seriesDir(stored) != seriesDir(series) {
			t.Errorf("%s: stored %+v, in memory %+v", title, stored, series)
		}
		return stored, dir
	}
	if series, dir := add(1, "Old", true); seriesDir(series) != dir {
		t.Errorf("folder moved from %q to %q", dir, seriesDir(series))
	}
	if series, dir := add(2, "New", false); series.FolderPath != "" || seriesDir(series) == dir {
		t.Errorf("a series without a folder should be named with its id, got %q", seriesDir(series))
	}
}
