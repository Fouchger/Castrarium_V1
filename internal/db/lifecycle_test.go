package db

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testDB connects to the throwaway database test/unit.sh starts. The tables
// are emptied, so TEST_DATABASE_URL must never point at real data.
func testDB(t *testing.T) (context.Context, *pgxpool.Pool, int, int) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, dsn)
	must(t, err)
	t.Cleanup(pool.Close)
	must(t, Migrate(ctx, pool))
	_, err = pool.Exec(ctx, `TRUNCATE media, blocklist, movie_library, series_library, "user" RESTART IDENTITY CASCADE`)
	must(t, err)
	var userID int
	must(t, pool.QueryRow(ctx, `INSERT INTO "user" (email, permissions) VALUES ('t@example.test', 2) RETURNING id`).Scan(&userID))
	profileID, err := DefaultQualityProfileID(ctx, pool, models.MediaMovie)
	must(t, err)
	return ctx, pool, userID, profileID
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func mediaStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID, want int) {
	t.Helper()
	m, err := GetMediaByTmdb(ctx, pool, mediaType, tmdbID)
	must(t, err)
	if m.Status != want {
		t.Fatalf("%s %d status = %d, want %d", mediaType, tmdbID, m.Status, want)
	}
}

func TestMovieRequestLifecycle(t *testing.T) {
	ctx, pool, user, profile := testDB(t)
	req, err := CreateRequest(ctx, pool, "movie", 1, nil, user, true)
	must(t, err)
	mediaStatus(t, ctx, pool, "movie", 1, models.MediaStatusProcessing)

	movie, err := AddMovieToLibrary(ctx, pool, 1, "A", 2024, "", profile, "/movies")
	must(t, err)
	must(t, MarkMovieImported(ctx, pool, movie.ID, "Bluray-1080p"))

	done, err := CompleteRequests(ctx, pool, "movie", 1, false)
	must(t, err)
	if len(done) != 1 {
		t.Fatalf("completed %d requests, want 1", len(done))
	}
	if again, err := CompleteRequests(ctx, pool, "movie", 1, false); err != nil || len(again) != 0 {
		t.Fatalf("completed twice: %v %v", again, err)
	}
	_, err = UpdateRequestStatus(ctx, pool, req.ID, models.RequestStatusDeclined, user)
	must(t, err)
	mediaStatus(t, ctx, pool, "movie", 1, models.MediaStatusAvailable)
	must(t, DeleteRequest(ctx, pool, req.ID))
	mediaStatus(t, ctx, pool, "movie", 1, models.MediaStatusAvailable)
}

func TestBlocklistSurvivesScanAndTagRun(t *testing.T) {
	ctx, pool, user, _ := testDB(t)
	must(t, AddToBlocklist(ctx, pool, "movie", 2, "B", user))
	_, changed, err := MarkMediaAvailable(ctx, pool, "movie", 2)
	must(t, err)
	if changed {
		t.Fatal("a blocklisted title must not become available")
	}
	mediaStatus(t, ctx, pool, "movie", 2, models.MediaStatusBlocklisted)

	must(t, AddTagBlocklistEntry(ctx, pool, "movie", 2, "B", "99"))
	must(t, ClearTagBlocklistEntries(ctx, pool))
	if still, err := IsBlocklisted(ctx, pool, "movie", 2); err != nil || !still {
		t.Fatalf("manual entry removed by tag reprocessing (%v)", err)
	}
}

func TestSeriesRequestsBySeason(t *testing.T) {
	ctx, pool, user, profile := testDB(t)
	first, err := CreateRequest(ctx, pool, "tv", 3, []int{1}, user, true)
	must(t, err)

	series, err := AddSeriesToLibrary(ctx, pool, 3, "S", 2020, "", profile, "/tv")
	must(t, err)
	addSeason := func(number int, airDates ...string) {
		id, err := AddSeason(ctx, pool, series.ID, number)
		must(t, err)
		for i, date := range airDates {
			must(t, AddEpisode(ctx, pool, id, i+1, "e", date, "", 0))
		}
	}
	addSeason(0, "2020-01-01")
	addSeason(1, "2020-01-01", "2999-01-01")
	addSeason(2, "2021-01-01")
	must(t, MonitorRequestedSeasons(ctx, pool, series.ID, []int{1}, true))

	missing := func() (seasons []int) {
		eps, err := ListMissingEpisodes(ctx, pool)
		must(t, err)
		for _, e := range eps {
			seasons = append(seasons, e.SeasonNumber)
		}
		return seasons
	}
	// Only the aired episode of the requested season: no special, no
	// unaired episode, no other season.
	if got := missing(); !slices.Equal(got, []int{1}) {
		t.Fatalf("missing seasons = %v, want [1]", got)
	}

	if _, err := CreateRequest(ctx, pool, "tv", 3, []int{1}, user, false); !errors.Is(err, ErrDuplicateRequest) {
		t.Fatalf("same season again: %v", err)
	}
	second, err := CreateRequest(ctx, pool, "tv", 3, []int{1, 2}, user, false)
	must(t, err)
	if !slices.Equal(second.Seasons, []int{2}) {
		t.Fatalf("second request seasons = %v, want [2]", second.Seasons)
	}

	ep, err := FindEpisode(ctx, pool, series.ID, 1, 1)
	must(t, err)
	must(t, MarkEpisodeImported(ctx, pool, ep.ID, "Bluray-1080p"))
	mediaStatus(t, ctx, pool, "tv", 3, models.MediaStatusPartiallyAvailable)
	done, err := CompleteRequests(ctx, pool, "tv", 3, false)
	must(t, err)
	if len(done) != 1 || done[0].ID != first.ID {
		t.Fatalf("completed %+v, want only the season 1 request", done)
	}
	_, err = UpdateRequestStatus(ctx, pool, second.ID, models.RequestStatusDeclined, user)
	must(t, err)
	mediaStatus(t, ctx, pool, "tv", 3, models.MediaStatusPartiallyAvailable)

	// A new season follows the latest one: unmonitored now, monitored once
	// the latest season has been requested.
	addSeason(3, "2022-01-01")
	if got := missing(); len(got) != 0 {
		t.Fatalf("season 3 should be unmonitored, missing = %v", got)
	}
	must(t, MonitorRequestedSeasons(ctx, pool, series.ID, []int{3}, false))
	addSeason(4, "2023-01-01")
	if got := missing(); !slices.Equal(got, []int{3, 4}) {
		t.Fatalf("missing seasons = %v, want [3 4]", got)
	}
}
