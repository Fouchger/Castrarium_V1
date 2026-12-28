package httpapi

import (
	"context"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/naming"
)

// A series added without a root folder goes to a series folder, not to
// whichever sorts first (#630).
func TestAddSeriesDefaults(t *testing.T) {
	s := signInServer(t)
	ctx := context.Background()
	for path, mediaType := range map[string]string{"/data/movies": "movie", "/data/downloads": "download", "/data/series": "tv"} {
		if _, err := db.AddRootFolder(ctx, s.DB, path, mediaType); err != nil {
			t.Fatal(err)
		}
	}
	var body addSeriesBody
	if err := body.applyDefaults(ctx, s.DB); err != nil {
		t.Fatal(err)
	}
	if body.RootFolder != "/data/series" || body.Monitor != "all" || body.SeriesType != "standard" {
		t.Errorf("defaults = %q, %q, %q", body.RootFolder, body.Monitor, body.SeriesType)
	}
	for _, bad := range []addSeriesBody{{Monitor: "sometimes"}, {SeriesType: "soap"}, {RootFolder: "/etc"}} {
		if err := bad.applyDefaults(ctx, s.DB); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestApplyAddOptions(t *testing.T) {
	s, series, _, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	tag, err := db.AddTag(ctx, s.DB, "kept")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		monitor   string
		monitored bool
	}{{"none", false}, {"all", true}} {
		s.applyAddOptions(ctx, series, addSeriesBody{Monitor: test.monitor, Tags: []int{tag.ID}})
		episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(episodes) == 0 || episodes[0].Monitored != test.monitored {
			t.Errorf("monitor %s: episodes %+v", test.monitor, episodes)
		}
	}
	var tags int
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM series_tag WHERE series_id = $1", series.ID).Scan(&tags); err != nil {
		t.Fatal(err)
	}
	if tags != 1 {
		t.Errorf("tags = %d, want 1", tags)
	}
}

// Two series may not be given one folder.
func TestNewSeriesFolderIsItsOwn(t *testing.T) {
	s, series, _, root := oneEpisodeSeries(t)
	ctx := context.Background()
	if err := s.checkNewSeriesFolder(ctx, requested(2, series.Title, series.Year, root)); err == nil {
		t.Error("a second series was given the folder of the first")
	}
	if err := s.checkNewSeriesFolder(ctx, requested(2, "Another", series.Year, root)); err != nil {
		t.Errorf("a folder of its own: %v", err)
	}
	if err := s.checkNewSeriesFolder(ctx, requested(series.TmdbID, series.Title, series.Year, root)); err != nil {
		t.Errorf("already in the library: %v", err)
	}
}

// Approving a request follows the same rule.
func TestRequestedSeriesFolderIsItsOwn(t *testing.T) {
	s, series, _, root := oneEpisodeSeries(t)
	ctx := context.Background()
	if _, _, err := s.addRequestedSeries(ctx, requested(2, series.Title, series.Year, root), series.QualityProfileID); err == nil {
		t.Error("a requested series was given the folder of another")
	}
	entry, added, err := s.addRequestedSeries(ctx, requested(series.TmdbID, series.Title, series.Year, root), series.QualityProfileID)
	if err != nil || added || entry.ID != series.ID {
		t.Errorf("already in the library: %v, %v, %v", entry.ID, added, err)
	}
	if _, added, err = s.addRequestedSeries(ctx, requested(3, "Another", series.Year, root), series.QualityProfileID); err != nil || !added {
		t.Errorf("a folder of its own: %v, %v", added, err)
	}
}

func requested(tmdbID int, title string, year int, root string) models.SeriesLibraryEntry {
	return models.SeriesLibraryEntry{TmdbID: tmdbID, Title: title, Year: year, RootFolder: root}
}

// The folder checked is the one the series will have, its ids included.
func TestNewSeriesFolderCheckUsesIDs(t *testing.T) {
	s, series, _, root := oneEpisodeSeries(t)
	ctx := context.Background()
	previous := naming.Current()
	t.Cleanup(func() { naming.Set(previous) })
	config := previous
	config.SeriesFolderFormat = "{Series Title} {tvdb-{TvdbId}}"
	naming.Set(config)

	// Without an id the two would have one folder name. With its id the new one has its own.
	taken := requested(2, series.Title, series.Year, root)
	if err := s.checkNewSeriesFolder(ctx, taken); err == nil {
		t.Error("a second series was given the folder of the first")
	}
	taken.TvdbID = 42
	if err := s.checkNewSeriesFolder(ctx, taken); err != nil {
		t.Errorf("the id gives it a folder of its own: %v", err)
	}
}

// oneEpisodeSeries is a series of one season in a root folder of its own.
func oneEpisodeSeries(t *testing.T) (*Server, models.SeriesLibraryEntry, int, string) {
	t.Helper()
	s := signInServer(t)
	ctx := context.Background()
	root := t.TempDir()
	if _, err := db.AddRootFolder(ctx, s.DB, root, "tv"); err != nil {
		t.Fatal(err)
	}
	profile, err := db.DefaultQualityProfileID(ctx, s.DB, models.MediaSeries)
	if err != nil {
		t.Fatal(err)
	}
	series, err := db.AddSeriesToLibrary(ctx, s.DB, 1, "Show", 2024, "", profile, root)
	if err != nil {
		t.Fatal(err)
	}
	season, err := db.AddSeason(ctx, s.DB, series.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddEpisode(ctx, s.DB, season, 1, "One", "2024-01-01", "", 30); err != nil {
		t.Fatal(err)
	}
	return s, series, season, root
}
