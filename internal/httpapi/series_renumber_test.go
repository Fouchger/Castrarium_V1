package httpapi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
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
	if len(got.Blockers) != 0 || len(got.Unmapped) != 1 || got.Unmapped[0].Episode != 2 ||
		!slices.Equal(got.Changes, []renumberEpisode{{"One", 1, 1, 2, 1}}) {
		t.Errorf("plan %+v", got)
	}

	// Each of these stops it: a file with no path, a download on the way, and TVDB listing another episode at the
	// number of an unmatched one.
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
	for _, want := range []string{"not recorded", "not yet imported", "S01E02"} {
		if !strings.Contains(blockers, want) {
			t.Errorf("blockers lack %q:\n%s", want, blockers)
		}
	}
}
