package httpapi

import (
	"context"
	"errors"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/Fouchger/Castrarium/internal/tvdb"
)

func TestRefreshOfARenumberedSeriesReadsTVDB(t *testing.T) {
	s, series, _, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	first, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetSeriesExternalIDs(ctx, s.DB, series.ID, 42, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.RenumberSeries(ctx, s.DB, series.ID,
		[]db.EpisodeNumbering{{EpisodeID: first.ID, Season: 2, Number: 1, TvdbID: 10}}, false); err != nil {
		t.Fatal(err)
	}
	previous := tvdbEpisodes
	t.Cleanup(func() { tvdbEpisodes = previous })

	// rows lists the series as TVDB episode ID to title, by season and number.
	rows := func() map[[2]int]string {
		t.Helper()
		episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[[2]int]string{}
		for _, e := range episodes {
			out[[2]int{e.SeasonNumber, e.EpisodeNumber}] = e.Title
		}
		return out
	}
	// TMDB's season 1 would put the old numbering back.
	details := tmdb.TvDetails{}

	tvdbEpisodes = func(int) ([]tvdb.Episode, error) { return nil, errors.New("down") }
	syncSeriesEpisodes(ctx, s.DB, series.ID, series.TmdbID, details)
	if got := rows(); len(got) != 1 || got[[2]int{2, 1}] != "One" {
		t.Errorf("TVDB down: %v", got)
	}

	tvdbEpisodes = func(id int) ([]tvdb.Episode, error) {
		if id != 42 {
			t.Errorf("asked for series %d", id)
		}
		return []tvdb.Episode{
			{ID: 10, SeasonNumber: 2, EpisodeNumber: 1, Name: "First", AirDate: "2024-01-01", AbsoluteNumber: 1},
			{ID: 11, SeasonNumber: 2, EpisodeNumber: 2, AbsoluteNumber: 2},
			{ID: 99, SeasonNumber: 2, EpisodeNumber: 2, Name: "Listed twice"},
		}, nil
	}
	syncSeriesEpisodes(ctx, s.DB, series.ID, series.TmdbID, details)
	if got := rows(); len(got) != 2 || got[[2]int{2, 1}] != "First" || got[[2]int{2, 2}] != "TBA" {
		t.Errorf("refreshed: %v", got)
	}
	var id, tvdbID, absolute int
	if err := s.DB.QueryRow(ctx, `SELECT e.id, e.tvdb_id, e.absolute_number FROM episode e JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1 AND e.episode_number = 1`, series.ID).Scan(&id, &tvdbID, &absolute); err != nil {
		t.Fatal(err)
	}
	if id != first.ID || tvdbID != 10 || absolute != 1 {
		t.Errorf("row %d, TVDB %d, absolute %d; want row %d kept", id, tvdbID, absolute, first.ID)
	}
}
