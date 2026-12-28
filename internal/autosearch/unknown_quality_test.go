package autosearch

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
)

// searchDB is a database of this package's own, as packages run in parallel.
func searchDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	const name = "autosearch_test"
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateIndexer(ctx, pool, db.Indexer{Name: "spy", Enabled: true, Protocol: "torrent", Implementation: "torznab", BaseURL: "http://spy.invalid"}); err != nil {
		t.Fatal(err)
	}
	return pool
}

// The automatic search does not look for a replacement of a file of unknown
// quality, even when the user presses Search (#635).
func TestSearchSkipsUnknownQuality(t *testing.T) {
	pool := searchDB(t)
	ctx := context.Background()

	movieProfile, err := db.DefaultQualityProfileID(ctx, pool, models.MediaMovie)
	if err != nil {
		t.Fatal(err)
	}
	seriesProfile, err := db.DefaultQualityProfileID(ctx, pool, models.MediaSeries)
	if err != nil {
		t.Fatal(err)
	}
	// A cutoff above SDTV, so that an SDTV episode is still wanted.
	profile, err := db.GetQualityProfile(ctx, pool, seriesProfile)
	if err != nil {
		t.Fatal(err)
	}
	profile.UpgradeAllowed, profile.Cutoff = true, profile.Items[len(profile.Items)-1].Label()
	if _, err := db.SaveQualityProfile(ctx, pool, profile); err != nil {
		t.Fatal(err)
	}
	movie, err := db.AddMovieToLibrary(ctx, pool, 1, "Film", 2024, "", movieProfile, "/data/movies")
	if err != nil {
		t.Fatal(err)
	}
	series, err := db.AddSeriesToLibrary(ctx, pool, 2, "Show", 2024, "", seriesProfile, "/data/series")
	if err != nil {
		t.Fatal(err)
	}
	season, err := db.AddSeason(ctx, pool, series.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AddEpisode(ctx, pool, season, 1, "One", "2024-01-01", "", 30); err != nil {
		t.Fatal(err)
	}
	episodes, err := db.ListSeriesEpisodes(ctx, pool, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ApplyEpisodeMonitor(ctx, pool, series.ID, "all"); err != nil {
		t.Fatal(err)
	}

	searches := 0
	movies := MovieSearcher{Pool: pool, Search: func(context.Context, db.Indexer, indexers.MovieQuery) ([]indexers.Release, error) {
		searches++
		return nil, nil
	}}
	shows := EpisodeSearcher{Pool: pool, Search: func(context.Context, db.Indexer, string, []int) ([]indexers.Release, error) {
		searches++
		return nil, nil
	}}

	for _, test := range []struct {
		quality  string
		searched bool
	}{{models.QualityUnknown, false}, {"SDTV", true}} {
		if err := db.MarkMovieImported(ctx, pool, movie.ID, test.quality); err != nil {
			t.Fatal(err)
		}
		if err := db.MarkEpisodeImported(ctx, pool, episodes[0].ID, test.quality); err != nil {
			t.Fatal(err)
		}
		searches = 0
		if _, err := movies.SearchAndGrab(ctx, movie.ID, true); err != nil {
			t.Fatal(err)
		}
		if (searches > 0) != test.searched {
			t.Errorf("movie of quality %s: %d searches", test.quality, searches)
		}
		searches = 0
		if err := shows.searchAndGrab(ctx, episodeSearchPayload{EpisodeID: episodes[0].ID, UserInvoked: true}, nil); err != nil {
			t.Fatal(err)
		}
		if (searches > 0) != test.searched {
			t.Errorf("episode of quality %s: %d searches", test.quality, searches)
		}
	}
}
