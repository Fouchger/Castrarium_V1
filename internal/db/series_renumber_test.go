package db

import (
	"fmt"
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
)

func TestRenumberSeries(t *testing.T) {
	ctx, pool, _, _ := testDB(t)
	profile, err := DefaultQualityProfileID(ctx, pool, models.MediaSeries)
	must(t, err)
	series, err := AddSeriesToLibrary(ctx, pool, 1, "Show", 2024, "", profile, "/tv")
	must(t, err)
	first, err := AddSeason(ctx, pool, series.ID, 1)
	must(t, err)
	ids := make([]int, 5) // by original episode number
	for n := 1; n <= 4; n++ {
		must(t, AddEpisode(ctx, pool, first, n, fmt.Sprintf("Old %d", n), "2024-01-0"+fmt.Sprint(n), "", 30))
		e, err := FindEpisode(ctx, pool, series.ID, 1, n)
		must(t, err)
		ids[n] = e.ID
	}
	must(t, MarkEpisodeImported(ctx, pool, ids[3], "720p"))
	must(t, SetEpisodeFile(ctx, pool, ids[3], "/tv/Show/S01E03.mkv", 7))
	must(t, SetEpisodesMonitored(ctx, pool, []int{ids[4]}, false))
	_, err = pool.Exec(ctx, `INSERT INTO download_history (episode_id, event_type, source_title) VALUES ($1, 'grabbed', 'r')`, ids[3])
	must(t, err)

	// rows lists the series as "season x number = id title".
	rows := func() []string {
		t.Helper()
		found, err := pool.Query(ctx, `SELECT s.season_number, e.episode_number, e.id, e.title FROM season s
			LEFT JOIN episode e ON e.season_id = s.id WHERE s.series_id = $1 ORDER BY 1, 2`, series.ID)
		must(t, err)
		defer found.Close()
		var out []string
		for found.Next() {
			var season, number, id int
			var title string
			must(t, found.Scan(&season, &number, &id, &title))
			out = append(out, fmt.Sprintf("%dx%d=%d %s", season, number, id, title))
		}
		must(t, found.Err())
		return out
	}
	line := func(season, number, was int, title string) string {
		return fmt.Sprintf("%dx%d=%d %s", season, number, ids[was], title)
	}

	// Episode 2 wants the number episode 3 holds, and 3 is not moving.
	before := rows()
	blocked, err := RenumberSeries(ctx, pool, series.ID, []EpisodeNumbering{{EpisodeID: ids[2], Season: 1, Number: 3}}, false)
	must(t, err)
	if !slices.Equal(blocked, []int{ids[3]}) || !slices.Equal(rows(), before) {
		t.Errorf("blocked %v, rows %v", blocked, rows())
	}
	if _, err := RenumberSeries(ctx, pool, series.ID, []EpisodeNumbering{
		{EpisodeID: ids[1], Season: 1, Number: 9}, {EpisodeID: ids[2], Season: 1, Number: 9}}, false); err == nil {
		t.Error("two episodes were given one number")
	}

	// Two swap, and the other two become a second season.
	to := []EpisodeNumbering{
		{EpisodeID: ids[1], Season: 1, Number: 2, Absolute: 2, TvdbID: 12},
		{EpisodeID: ids[2], Season: 1, Number: 1, Absolute: 1, TvdbID: 11},
		{EpisodeID: ids[3], Season: 2, Number: 1, Absolute: 3, TvdbID: 13, Title: "New 3", AirDate: "2024-02-01"},
		{EpisodeID: ids[4], Season: 2, Number: 2, Absolute: 4, TvdbID: 14},
	}
	want := []string{line(1, 1, 2, "Old 2"), line(1, 2, 1, "Old 1"), line(2, 1, 3, "New 3"), line(2, 2, 4, "Old 4")}
	for _, run := range []string{"first", "again"} {
		blocked, err = RenumberSeries(ctx, pool, series.ID, to, false)
		must(t, err)
		if len(blocked) != 0 || !slices.Equal(rows(), want) {
			t.Errorf("%s: blocked %v, rows %v, want %v", run, blocked, rows(), want)
		}
	}

	var path, aired string
	var hasFile, unmonitored, season bool
	var absolute, tvdbID, history int
	must(t, pool.QueryRow(ctx, `SELECT e.file_path, e.has_file, to_char(e.air_date, 'YYYY-MM-DD'), e.absolute_number,
		e.tvdb_id, s.monitored, (SELECT count(*) FROM download_history WHERE episode_id = e.id),
		(SELECT NOT monitored FROM episode WHERE id = $2)
		FROM episode e JOIN season s ON s.id = e.season_id WHERE e.id = $1`, ids[3], ids[4]).
		Scan(&path, &hasFile, &aired, &absolute, &tvdbID, &season, &history, &unmonitored))
	if path != "/tv/Show/S01E03.mkv" || !hasFile || aired != "2024-02-01" || absolute != 3 || tvdbID != 13 ||
		!season || history != 1 || !unmonitored {
		t.Errorf("file %q %v, aired %s, numbers %d %d, season monitored %v, history %d, episode 4 unmonitored %v",
			path, hasFile, aired, absolute, tvdbID, season, history, unmonitored)
	}

	// A season left empty goes.
	blocked, err = RenumberSeries(ctx, pool, series.ID, []EpisodeNumbering{
		{EpisodeID: ids[3], Season: 1, Number: 3}, {EpisodeID: ids[4], Season: 1, Number: 4}}, false)
	must(t, err)
	if got := rows(); len(blocked) != 0 || len(got) != 4 || got[3][:3] != "1x4" {
		t.Errorf("merged back: blocked %v, rows %v", blocked, got)
	}
}
