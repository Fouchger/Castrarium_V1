package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/Fouchger/Castrarium/internal/tvdb"
)

func fakeTVDBList(t *testing.T, episodes []tvdb.Episode, err error) {
	t.Helper()
	previous := tvdbEpisodes
	t.Cleanup(func() { tvdbEpisodes = previous })
	tvdbEpisodes = func(int) ([]tvdb.Episode, error) { return episodes, err }
}

func TestPlanRenumber(t *testing.T) {
	s, series, season, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	if err := db.AddEpisode(ctx, s.DB, season, 2, "Two", "2024-01-08", "", 30); err != nil {
		t.Fatal(err)
	}
	plan := func() (renumberPlan, error) {
		t.Helper()
		series, err := db.GetSeriesLibraryEntry(ctx, s.DB, series.ID)
		if err != nil {
			t.Fatal(err)
		}
		return s.planRenumber(ctx, series)
	}
	if _, err := plan(); !errors.Is(err, errCannotRenumber) {
		t.Errorf("no TVDB id: %v", err)
	}
	if err := db.SetSeriesExternalIDs(ctx, s.DB, series.ID, 42, "", ""); err != nil {
		t.Fatal(err)
	}
	fakeTVDBList(t, nil, errors.New("down"))
	if _, err := plan(); !errors.Is(err, errCannotRenumber) {
		t.Errorf("TVDB down: %v", err)
	}

	// TVDB numbers the first episode 2x01, and knows nothing of the second.
	fakeTVDBList(t, []tvdb.Episode{{ID: 10, SeasonNumber: 2, EpisodeNumber: 1, Name: "One", AirDate: "2024-01-01"}}, nil)
	got, err := plan()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Blockers) != 0 || len(got.Unmapped) != 1 || got.Unmapped[0].Episode != 2 || !got.Unmapped[0].Removed ||
		!slices.Equal(got.Changes, []renumberEpisode{{Title: "One", Season: 1, Episode: 1, NewSeason: 2, NewEpisode: 1}}) {
		t.Errorf("plan %+v", got)
	}

	// A file with no path stops it. A download on the way is counted, for the user to decide.
	first, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkEpisodeImported(ctx, s.DB, first.ID, "720p"); err != nil {
		t.Fatal(err)
	}
	// Refresh & Scan leaves a series with no folder alone, so the file stays unrecorded.
	if err := db.AddEpisodeDownloadHistory(ctx, s.DB, first.ID, "grabbed", "r", "720p", "abc", "i"); err != nil {
		t.Fatal(err)
	}
	fakeTVDBList(t, []tvdb.Episode{
		{ID: 10, SeasonNumber: 2, EpisodeNumber: 1, Name: "One", AirDate: "2024-01-01"},
		{ID: 11, SeasonNumber: 1, EpisodeNumber: 2, Name: "Another", AirDate: "2023-05-05"},
	}, nil)
	got, err = plan()
	if err != nil {
		t.Fatal(err)
	}
	blockers := strings.Join(got.Blockers, "\n")
	for _, want := range []string{"not recorded"} {
		if !strings.Contains(blockers, want) {
			t.Errorf("blockers lack %q:\n%s", want, blockers)
		}
	}
	if got.Downloads != 1 || strings.Contains(blockers, "S01E02") {
		t.Errorf("downloads %d, blockers:\n%s", got.Downloads, blockers)
	}

	// An unmatched episode at a number TVDB uses stops it only when it has a file.
	second, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkEpisodeImported(ctx, s.DB, second.ID, "720p"); err != nil {
		t.Fatal(err)
	}
	if got, err = plan(); err != nil || !strings.Contains(strings.Join(got.Blockers, "\n"), "S01E02") {
		t.Errorf("an unmatched file: %v, %v", got.Blockers, err)
	}
}

// Applying renumbers the rows, adds what TVDB has more, removes what it no longer lists and marks the series.
func TestRenumberSeriesAndRefresh(t *testing.T) {
	s, series, season, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	if err := db.AddEpisode(ctx, s.DB, season, 2, "Gone", "2024-03-03", "", 30); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSeriesExternalIDs(ctx, s.DB, series.ID, 42, "", ""); err != nil {
		t.Fatal(err)
	}
	first, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeTVDBList(t, []tvdb.Episode{
		{ID: 10, SeasonNumber: 2, EpisodeNumber: 1, Name: "One", AirDate: "2024-01-01"},
		{ID: 11, SeasonNumber: 2, EpisodeNumber: 2, Name: "New", AirDate: "2025-01-01"},
	}, nil)
	previous := tvDetails
	t.Cleanup(func() { tvDetails = previous })
	tvDetails = func(int) (tmdb.TvDetails, error) { return tmdb.TvDetails{}, nil }

	route := chi.NewRouteContext()
	route.URLParams.Add("id", strconv.Itoa(series.ID))
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	response := httptest.NewRecorder()
	s.handleRenumberSeries(response, request.WithContext(context.WithValue(ctx, chi.RouteCtxKey, route)))
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body)
	}
	episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range episodes {
		got[e.Title] = e.SeasonNumber*100 + e.EpisodeNumber
		if e.Title == "One" && e.ID != first.ID {
			t.Errorf("the row of the first episode was replaced")
		}
	}
	if len(got) != 2 || got["One"] != 201 || got["New"] != 202 {
		t.Errorf("episodes %v", got)
	}
	stored, err := db.GetSeriesLibraryEntry(ctx, s.DB, series.ID)
	if err != nil || stored.Numbering != "tvdb" {
		t.Errorf("numbering %q, %v", stored.Numbering, err)
	}
}

// A new series takes the provider's numbering, which the title page showed; one already in the library keeps its own.
func TestSeriesNumberingFollowsTheLibrary(t *testing.T) {
	s, series, _, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	before, err := settingsapi.Get(ctx, s.DB)
	if err != nil {
		t.Fatal(err)
	}
	set := func(provider string) {
		t.Helper()
		if _, err := settingsapi.Update(ctx, s.DB, func(m *settingsapi.Main) { m.MetadataSettings.Tv = provider }); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { set(before.MetadataSettings.Tv) })
	set(settingsapi.MetadataProviderTvdb)
	fakeTVDBList(t, []tvdb.Episode{{ID: 10, SeasonNumber: 3, EpisodeNumber: 1, Name: "TVDB"}}, nil)

	if got := s.seriesNumbering(ctx, series.TmdbID, nil); got != "tmdb" {
		t.Errorf("a TMDB numbered series shows %q", got)
	}
	if got := s.seriesNumbering(ctx, 999, nil); got != "tvdb" {
		t.Errorf("a series not in the library shows %q", got)
	}
	added, err := db.AddSeriesToLibrary(ctx, s.DB, 2, "New", 2024, "", series.QualityProfileID, series.RootFolder)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetSeriesExternalIDs(ctx, s.DB, added.ID, 43, "", ""); err != nil {
		t.Fatal(err)
	}
	syncSeriesEpisodes(ctx, s.DB, added.ID, added.TmdbID, tmdb.TvDetails{TvdbID: 43})
	if _, err := db.FindEpisode(ctx, s.DB, added.ID, 3, 1); err != nil {
		t.Errorf("the new series was not numbered by TVDB: %v", err)
	}
	if got := s.seriesNumbering(ctx, added.TmdbID, nil); got != "tvdb" {
		t.Errorf("after adding: %q", got)
	}
}

// A download which will never finish can be given up, and an unmatched episode without a file gives way to the episode
// which moves onto its number.
func TestRenumberWithAStuckDownloadAndAnUnmatchedSpecial(t *testing.T) {
	s, series, season, _ := oneEpisodeSeries(t)
	ctx := context.Background()
	if err := db.AddEpisode(ctx, s.DB, season, 2, "Unmatched", "2024-03-03", "", 30); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSeriesExternalIDs(ctx, s.DB, series.ID, 42, "", ""); err != nil {
		t.Fatal(err)
	}
	first, err := db.FindEpisode(ctx, s.DB, series.ID, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddEpisodeDownloadHistory(ctx, s.DB, first.ID, "grabbed", "r", "720p", "stuck", "i"); err != nil {
		t.Fatal(err)
	}
	fakeTVDBList(t, []tvdb.Episode{{ID: 10, SeasonNumber: 1, EpisodeNumber: 2, Name: "One", AirDate: "2024-01-01"}}, nil)
	previous := tvDetails
	t.Cleanup(func() { tvDetails = previous })
	tvDetails = func(int) (tmdb.TvDetails, error) { return tmdb.TvDetails{}, nil }

	post := func(target string) int {
		t.Helper()
		route := chi.NewRouteContext()
		route.URLParams.Add("id", strconv.Itoa(series.ID))
		request := httptest.NewRequest(http.MethodPost, target, nil)
		response := httptest.NewRecorder()
		s.handleRenumberSeries(response, request.WithContext(context.WithValue(ctx, chi.RouteCtxKey, route)))
		return response.Code
	}
	if code := post("/"); code != http.StatusConflict {
		t.Fatalf("with a download on the way: %d", code)
	}
	if code := post("/?giveUpDownloads=true"); code != http.StatusOK {
		t.Fatalf("giving up: %d", code)
	}
	if n, err := db.CountPendingEpisodeGrabs(ctx, s.DB, series.ID); err != nil || n != 0 {
		t.Errorf("pending %d, %v", n, err)
	}
	episodes, err := db.ListSeriesEpisodes(ctx, s.DB, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(episodes) != 1 || episodes[0].ID != first.ID || episodes[0].EpisodeNumber != 2 {
		t.Errorf("episodes %+v", episodes)
	}
}
