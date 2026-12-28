package httpapi

import (
	"context"
	"os"
	"path/filepath"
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
	library := t.TempDir()
	tmdbID := 0
	// check adds a series under root, with or without its folder, and says whether the ids moved it.
	check := func(name, root string, onDisk, isNew, kept bool) {
		t.Helper()
		tmdbID++
		series, err := db.AddSeriesToLibrary(ctx, s.DB, tmdbID, name, 2020, "", profile, root)
		if err != nil {
			t.Fatal(err)
		}
		dir := seriesDir(series)
		if onDisk {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		setSeriesExternalIDs(ctx, s.DB, &series, 42, "tt0000042", isNew)
		stored, err := db.GetSeriesLibraryEntry(ctx, s.DB, series.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.TvdbID != 42 || series.TvdbID != 42 || seriesDir(stored) != seriesDir(series) {
			t.Errorf("%s: stored %+v, in memory %+v", name, stored, series)
		}
		if (seriesDir(stored) == dir) != kept {
			t.Errorf("%s: folder %q became %q", name, dir, seriesDir(stored))
		}
	}
	check("On disk", library, true, false, true)
	check("Never had a folder", library, false, false, false)
	// An unmounted drive leaves its root missing or empty, which says nothing about the folder.
	check("Root missing", filepath.Join(library, "gone"), false, false, true)
	check("Root empty", t.TempDir(), false, false, true)
	check("Being added", t.TempDir(), false, true, false)
}
