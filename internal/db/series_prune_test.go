package db

import (
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestPruneEpisodesAndRenumberRequests(t *testing.T) {
	ctx, pool, userID, _ := testDB(t)
	profile, err := DefaultQualityProfileID(ctx, pool, models.MediaSeries)
	must(t, err)
	series, err := AddSeriesToLibrary(ctx, pool, 1, "Show", 2024, "", profile, "/tv")
	must(t, err)
	episode := func(season, number int) int {
		t.Helper()
		id, err := AddSeason(ctx, pool, series.ID, season)
		must(t, err)
		must(t, AddEpisode(ctx, pool, id, number, "", "2024-01-01", "", 30))
		e, err := FindEpisode(ctx, pool, series.ID, season, number)
		must(t, err)
		return e.ID
	}
	kept, withFile, grabbed, gone := episode(1, 1), episode(1, 2), episode(1, 3), episode(1, 4)
	unread, dropped := episode(2, 1), episode(3, 1)
	must(t, MarkEpisodeImported(ctx, pool, withFile, "720p"))
	must(t, AddEpisodeDownloadHistory(ctx, pool, grabbed, models.DownloadEventGrabbed, "r", "720p", "abc", "i"))
	must(t, AddEpisodeDownloadHistory(ctx, pool, gone, models.DownloadEventFailed, "old", "720p", "def", "i"))

	ids := func() []int {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT e.id FROM episode e JOIN season s ON s.id = e.season_id
			WHERE s.series_id = $1 ORDER BY e.id`, series.ID)
		must(t, err)
		defer rows.Close()
		var out []int
		for rows.Next() {
			var id int
			must(t, rows.Scan(&id))
			out = append(out, id)
		}
		must(t, rows.Err())
		return out
	}
	// A source which says nothing removes nothing.
	must(t, PruneEpisodes(ctx, pool, series.ID, nil, nil))
	if len(ids()) != 6 {
		t.Fatalf("episodes %v", ids())
	}
	// Season 1 now has one episode, season 2 could not be read and season 3 is gone.
	must(t, PruneEpisodes(ctx, pool, series.ID, []int{1, 2}, map[int][]int{1: {1}}))
	if want := []int{kept, withFile, grabbed, unread}; !slices.Equal(ids(), want) {
		t.Errorf("episodes %v, want %v without %d and %d", ids(), want, gone, dropped)
	}
	var seasons, history int
	must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM season WHERE series_id = $1),
		(SELECT count(*) FROM download_history WHERE source_title = 'old' AND episode_id IS NULL)`, series.ID).Scan(&seasons, &history))
	if seasons != 2 || history != 1 {
		t.Errorf("seasons %d, history %d", seasons, history)
	}

	// The request for season 1 follows its episodes into seasons 1 and 4.
	request, err := CreateRequest(ctx, pool, "tv", 1, []int{1, 2}, userID, true)
	must(t, err)
	blocked, err := RenumberSeries(ctx, pool, series.ID, []EpisodeNumbering{
		{EpisodeID: kept, Season: 1, Number: 1}, {EpisodeID: withFile, Season: 4, Number: 1}}, true)
	must(t, err)
	if len(blocked) != 0 {
		t.Fatalf("blocked %v", blocked)
	}
	request, err = GetRequestByID(ctx, pool, request.ID)
	must(t, err)
	rows, err := GetMediaSeasons(ctx, pool, request.MediaID)
	must(t, err)
	var numbers []int
	for _, season := range rows {
		numbers = append(numbers, season.SeasonNumber)
	}
	if want := []int{1, 2, 4}; !slices.Equal(request.Seasons, want) || !slices.Equal(numbers, want) {
		t.Errorf("request %v, media seasons %v, want %v", request.Seasons, numbers, want)
	}
}
