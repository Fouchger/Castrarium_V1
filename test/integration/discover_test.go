//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/discover"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

func newDiscoverTestDeps(t *testing.T) *db.MediaRepository {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}

	return db.NewMediaRepository(pool)
}

func TestDiscoverMovies_OverlaysMediaStatus(t *testing.T) {
	mediaRepo := newDiscoverTestDeps(t)
	ctx := context.Background()

	// +1, not a second uniqueTMDBID() call: two calls in quick succession can return the same
	// value on a clock with coarse resolution (time.Now().UnixNano() isn't guaranteed to tick
	// between them) -- this needs two genuinely distinct ids, not just two unique-looking calls.
	trackedTMDBID := uniqueTMDBID()
	untrackedTMDBID := trackedTMDBID + 1

	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedTMDBID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":2,"results":[
			{"id":` + strconv.FormatInt(trackedTMDBID, 10) + `,"title":"Tracked Movie"},
			{"id":` + strconv.FormatInt(untrackedTMDBID, 10) + `,"title":"Untracked Movie"}
		]}`))
	}))
	defer tmdb.Close()

	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo)

	resp, err := svc.DiscoverMovies(ctx, metadata.DiscoverMoviesOptions{Page: 1})
	if err != nil {
		t.Fatalf("DiscoverMovies() returned error: %v", err)
	}
	if len(resp.Results) != 2 {
		t.Fatalf("DiscoverMovies() = %d results, want 2", len(resp.Results))
	}

	tracked, untracked := resp.Results[0], resp.Results[1]
	if tracked.Status == nil || *tracked.Status != db.MediaStatusAvailable {
		t.Errorf("tracked movie Status = %v, want available", tracked.Status)
	}
	if untracked.Status != nil {
		t.Errorf("untracked movie Status = %v, want nil (no Castrarium record)", untracked.Status)
	}
}

func TestDiscoverTrending_OverlaysMediaStatusForMixedTypes(t *testing.T) {
	mediaRepo := newDiscoverTestDeps(t)
	ctx := context.Background()

	movieID := uniqueTMDBID()
	tvID := movieID + 1 // see the comment in TestDiscoverMovies_OverlaysMediaStatus on why not two separate calls
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, movieID, nil, db.MediaStatusPending, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (movie) returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, tvID, nil, db.MediaStatusProcessing, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (tv) returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":2,"results":[
			{"id":` + strconv.FormatInt(movieID, 10) + `,"title":"Trending Movie","media_type":"movie"},
			{"id":` + strconv.FormatInt(tvID, 10) + `,"name":"Trending Show","media_type":"tv"}
		]}`))
	}))
	defer tmdb.Close()

	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo)

	resp, err := svc.Trending(ctx, "all", "day", 1, "")
	if err != nil {
		t.Fatalf("Trending() returned error: %v", err)
	}
	if len(resp.Results) != 2 {
		t.Fatalf("Trending() = %d results, want 2", len(resp.Results))
	}
	if resp.Results[0].Status == nil || *resp.Results[0].Status != db.MediaStatusPending {
		t.Errorf("movie Status = %v, want pending", resp.Results[0].Status)
	}
	if resp.Results[1].Status == nil || *resp.Results[1].Status != db.MediaStatusProcessing {
		t.Errorf("tv Status = %v, want processing", resp.Results[1].Status)
	}
}
