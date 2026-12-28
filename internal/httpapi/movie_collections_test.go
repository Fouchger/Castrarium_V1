package httpapi

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

func TestCollectionSortTitle(t *testing.T) {
	for title, want := range map[string]string{
		"The Matrix Collection": "matrix collection", "A Quiet Place Collection": "quiet place collection",
		"Alien Collection": "alien collection",
	} {
		if got := collectionSortTitle(title); got != want {
			t.Errorf("collectionSortTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

// A collection is stored from its library movie, read from TMDB, adds its
// released movies once monitored, and goes with its last movie.
func TestRefreshCollections(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// A database of its own: other packages empty the shared one while this runs.
	admin, err := db.Connect(ctx, dsn)
	ok(err)
	t.Cleanup(admin.Close)
	_, err = admin.Exec(ctx, `DROP DATABASE IF EXISTS collections_test`)
	ok(err)
	_, err = admin.Exec(ctx, `CREATE DATABASE collections_test`)
	ok(err)
	own, err := url.Parse(dsn)
	ok(err)
	own.Path = "/collections_test"
	pool, err := db.Connect(ctx, own.String())
	ok(err)
	t.Cleanup(pool.Close)
	ok(db.Migrate(ctx, pool))

	collectionFetch, movieFetch := fetchCollection, fetchCollectionMovie
	t.Cleanup(func() { fetchCollection, fetchCollectionMovie = collectionFetch, movieFetch })
	fetchCollection = func(id int) (tmdb.CollectionDetails, error) {
		return tmdb.CollectionDetails{ID: id, Name: "The Test Collection", Parts: []tmdb.Result{
			{ID: 1, Title: "Owned", ReleaseDate: "2000-01-01"},
			{ID: 2, Title: "Missing", ReleaseDate: "2001-01-01"},
			{ID: 3, Title: "Excluded", ReleaseDate: "2002-01-01"},
			{ID: 4, Title: "Unreleased", ReleaseDate: "2999-01-01"},
		}}, nil
	}
	fetchCollectionMovie = func(id int) (tmdb.MovieDetails, error) {
		return tmdb.MovieDetails{}, fmt.Errorf("tmdb movie %d: offline", id)
	}

	profile, err := db.DefaultQualityProfileID(ctx, pool, models.MediaMovie)
	ok(err)
	owned, err := db.AddMovieToLibrary(ctx, pool, 1, "Owned", 2000, "", profile, "/movies")
	ok(err)
	_, err = pool.Exec(ctx, `UPDATE movie_library SET collection_tmdb_id = 9, collection_title = 'The Test Collection'`)
	ok(err)
	ok(db.AddImportExclusion(ctx, pool, 3, "Excluded"))

	refresh := func() {
		t.Helper()
		ok(RefreshCollections(ctx, pool, nil, true, func(string) {}))
	}
	count := func() (n int) {
		t.Helper()
		ok(pool.QueryRow(ctx, `SELECT count(*) FROM movie_library`).Scan(&n))
		return n
	}

	refresh()
	c, err := db.GetMovieCollection(ctx, pool, 9)
	ok(err)
	if c.Monitored || c.RootFolder != "/movies" || c.LastInfoSync == nil {
		t.Fatalf("stored collection = %+v", c)
	}
	if n := count(); n != 1 {
		t.Fatalf("an unmonitored collection added movies: %d", n)
	}

	ok(db.MonitorMovieCollection(ctx, pool, c))
	refresh()
	if n := count(); n != 2 {
		t.Fatalf("library has %d movies, want the owned and the missing one", n)
	}
	movies, err := db.ListCollectionMovies(ctx, pool, 9)
	ok(err)
	resource := collectionResourceOf(c, movies[9], c.LastInfoSync.UTC())
	if len(resource.Movies) != 4 || resource.MissingMovies != 1 {
		t.Fatalf("movies %d, missing %d", len(resource.Movies), resource.MissingMovies)
	}

	added, err := db.GetMovieLibraryEntryByTmdbID(ctx, pool, 2)
	ok(err)
	ok(db.RemoveMovieFromLibrary(ctx, pool, added.ID))
	_, err = db.GetMovieCollection(ctx, pool, 9)
	// The added movie has no TMDB collection recorded here, so the owned one
	// still holds the collection.
	ok(err)
	ok(db.RemoveMovieFromLibrary(ctx, pool, owned.ID))
	if _, err = db.GetMovieCollection(ctx, pool, 9); err != db.ErrNotFound {
		t.Fatalf("collection outlived its last movie: %v", err)
	}
}
