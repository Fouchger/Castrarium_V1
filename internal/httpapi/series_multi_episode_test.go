package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

// multiEpisodeSeries is a series of three episodes whose first two share one
// file.
func multiEpisodeSeries(t *testing.T) (*Server, models.SeriesLibraryEntry, []models.SeriesEpisode, string) {
	t.Helper()
	s := signInServer(t)
	ctx := context.Background()
	root := t.TempDir()
	profile, err := db.DefaultQualityProfileID(ctx, s.DB, models.MediaSeries)
	if err != nil {
		t.Fatal(err)
	}
	added, err := db.AddSeriesToLibrary(ctx, s.DB, 1, "Show", 2024, "", profile, root)
	if err != nil {
		t.Fatal(err)
	}
	season, err := db.AddSeason(ctx, s.DB, added.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	for number, title := range []string{"One", "Two", "Three"} {
		if err := db.AddEpisode(ctx, s.DB, season, number+1, title, "2024-01-01", "", 30); err != nil {
			t.Fatal(err)
		}
	}
	series, err := db.GetSeriesLibraryEntry(ctx, s.DB, added.ID)
	if err != nil {
		t.Fatal(err)
	}
	episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	double := filepath.Join(seriesDir(series), "Season 1", "Show S01E01E02.mkv")
	if err := os.MkdirAll(filepath.Dir(double), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(double, []byte("both"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, e := range episodes[:2] {
		if err := db.SetEpisodeFile(ctx, s.DB, e.ID, double, 4); err != nil {
			t.Fatal(err)
		}
	}
	return s, series, episodes, double
}

func download(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportKeepsMultiEpisodeFile(t *testing.T) {
	s, series, episodes, double := multiEpisodeSeries(t)
	source := download(t, t.TempDir(), "Show.S01E01.1080p.WEB-DL.mkv")
	_, err := s.importEpisode(context.Background(), series, episodes[0].ID, source, "WEBDL-1080p", "Show.S01E01.1080p.WEB-DL", false)
	if !errors.Is(err, errFileHoldsOtherEpisodes) {
		t.Fatalf("err = %v, want errFileHoldsOtherEpisodes", err)
	}
	if content, err := os.ReadFile(double); err != nil || string(content) != "both" {
		t.Errorf("the double episode file = %q, %v", content, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(double)); len(entries) != 1 {
		t.Errorf("the season folder holds %d files, want 1", len(entries))
	}
}

// Refused files in a pack are skipped; the rest of the pack is imported once.
func TestSeasonPackSkipsRefusedEpisodes(t *testing.T) {
	s, series, _, double := multiEpisodeSeries(t)
	pack := t.TempDir()
	for _, name := range []string{"Show.S01E01.1080p.WEB-DL.mkv", "Show.S01E02.1080p.WEB-DL.mkv", "Show.S01E03.1080p.WEB-DL.mkv"} {
		download(t, pack, name)
	}
	handled, failed, _ := s.importSeasonPack(context.Background(), series, pack, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", false)
	if !handled || failed {
		t.Errorf("handled, failed = %v, %v; want true, false", handled, failed)
	}
	if _, err := os.Stat(double); err != nil {
		t.Errorf("the double episode file: %v", err)
	}
}

// A pack of which every file is refused has not been imported.
func TestSeasonPackAllRefusedIsNotImported(t *testing.T) {
	s, series, _, _ := multiEpisodeSeries(t)
	only := t.TempDir()
	download(t, only, "Show.S01E01.1080p.WEB-DL.mkv")
	if _, failed, _ := s.importSeasonPack(context.Background(), series, only, "WEBDL-1080p", "Show.S01.1080p.WEB-DL", false); !failed {
		t.Error("a pack of which nothing was taken counts as imported")
	}
}
