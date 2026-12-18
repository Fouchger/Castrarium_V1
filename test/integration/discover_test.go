//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/discover"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

func newDiscoverTestDeps(t *testing.T) (*db.MediaRepository, *db.GeneralSettingsRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}

	return db.NewMediaRepository(pool), db.NewGeneralSettingsRepository(pool)
}

func TestDiscoverMovies_OverlaysMediaStatus(t *testing.T) {
	mediaRepo, _ := newDiscoverTestDeps(t)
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
	mediaRepo, _ := newDiscoverTestDeps(t)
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

func TestRecentlyAdded_NoPlexServerConfiguredReturnsEmpty(t *testing.T) {
	mediaRepo, _ := newDiscoverTestDeps(t)
	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL("http://unused.invalid", "test-key"), mediaRepo)

	resp, err := svc.RecentlyAdded(context.Background(), 72*time.Hour)
	if err != nil {
		t.Fatalf("RecentlyAdded() returned error: %v", err)
	}
	if resp.TotalResults != 0 || len(resp.Results) != 0 {
		t.Errorf("RecentlyAdded() with no Plex server configured = %+v, want an empty page", resp)
	}
}

func TestRecentlyAdded_CombinesLibrariesSkipsNoAgentOverlaysStatus(t *testing.T) {
	mediaRepo, _ := newDiscoverTestDeps(t)
	ctx := context.Background()

	movieID := uniqueTMDBID()
	tvID := movieID + 1
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, movieID, nil, db.MediaStatusPending, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (movie) returned error: %v", err)
	}

	plex := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/library/sections":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[
				{"key":"1","title":"Movies","type":"movie","agent":"tv.plex.agents.movie"},
				{"key":"2","title":"Shows","type":"show","agent":"tv.plex.agents.series"},
				{"key":"3","title":"Home Videos","type":"movie","agent":"com.plexapp.agents.none"}
			]}}`))
		case "/library/sections/1/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[
				{"ratingKey":"100","type":"movie","title":"A Movie","addedAt":1700000000,"Guid":[{"id":"tmdb://` + strconv.FormatInt(movieID, 10) + `"}]}
			]}}`))
		case "/library/sections/2/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[
				{"ratingKey":"200","type":"show","title":"A Show","addedAt":1700000100,"Guid":[{"id":"tmdb://` + strconv.FormatInt(tvID, 10) + `"}]}
			]}}`))
		case "/library/sections/3/all":
			t.Error("library 3 has no metadata agent -- should have been skipped")
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer plex.Close()

	svc := discover.NewService(
		metadata.NewTMDBClientWithBaseURL("http://unused.invalid", "test-key"),
		mediaRepo,
		discover.WithPlexServerClient(auth.NewPlexServerClient(plex.URL, "server-token")),
	)

	resp, err := svc.RecentlyAdded(ctx, 72*time.Hour)
	if err != nil {
		t.Fatalf("RecentlyAdded() returned error: %v", err)
	}
	if len(resp.Results) != 2 {
		t.Fatalf("RecentlyAdded() = %d results, want 2", len(resp.Results))
	}
	// Newest (the show, addedAt 1700000100) first.
	if resp.Results[0].MediaType != metadata.MediaTypeTV || resp.Results[0].ID != int(tvID) {
		t.Errorf("Results[0] = %+v, want the show first (newest)", resp.Results[0])
	}
	if resp.Results[1].MediaType != metadata.MediaTypeMovie || resp.Results[1].ID != int(movieID) {
		t.Errorf("Results[1] = %+v, want the movie second", resp.Results[1])
	}
	if resp.Results[1].Status == nil || *resp.Results[1].Status != db.MediaStatusPending {
		t.Errorf("movie Status = %v, want pending (overlaid from the existing Media record)", resp.Results[1].Status)
	}
	if resp.Results[0].Status != nil {
		t.Errorf("show Status = %v, want nil (no Media record exists for it)", resp.Results[0].Status)
	}
}

func TestDiscoverMovies_HideAvailableFiltersOutAvailableTitles(t *testing.T) {
	mediaRepo, settingsRepo := newDiscoverTestDeps(t)
	ctx := context.Background()

	availableID := uniqueTMDBID()
	pendingID := availableID + 1

	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, availableID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, pendingID, nil, db.MediaStatusPending, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	settings, err := settingsRepo.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	settings.HideAvailable = true
	if _, err := settingsRepo.UpdateGeneralSettings(ctx, *settings); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	// general_settings is a shared singleton row across this whole test binary run -- restore it
	// so a later test doesn't inherit HideAvailable=true.
	t.Cleanup(func() {
		reset := *settings
		reset.HideAvailable = false
		_, _ = settingsRepo.UpdateGeneralSettings(context.Background(), reset)
	})

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":2,"results":[
			{"id":` + strconv.FormatInt(availableID, 10) + `,"title":"Available Movie"},
			{"id":` + strconv.FormatInt(pendingID, 10) + `,"title":"Pending Movie"}
		]}`))
	}))
	defer tmdb.Close()

	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, discover.WithGeneralSettings(settingsRepo))

	resp, err := svc.DiscoverMovies(ctx, metadata.DiscoverMoviesOptions{Page: 1})
	if err != nil {
		t.Fatalf("DiscoverMovies() returned error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("DiscoverMovies() = %d results, want 1 (available movie hidden)", len(resp.Results))
	}
	if resp.Results[0].ID != int(pendingID) {
		t.Errorf("surviving result = %+v, want the pending movie", resp.Results[0])
	}
}

func TestDiscoverMovies_HideRequestedFiltersOutPendingAndProcessing(t *testing.T) {
	mediaRepo, settingsRepo := newDiscoverTestDeps(t)
	ctx := context.Background()

	pendingID := uniqueTMDBID()
	availableID := pendingID + 1

	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, pendingID, nil, db.MediaStatusPending, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, availableID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	settings, err := settingsRepo.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	settings.HideRequested = true
	if _, err := settingsRepo.UpdateGeneralSettings(ctx, *settings); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	t.Cleanup(func() {
		reset := *settings
		reset.HideRequested = false
		_, _ = settingsRepo.UpdateGeneralSettings(context.Background(), reset)
	})

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":2,"results":[
			{"id":` + strconv.FormatInt(pendingID, 10) + `,"title":"Pending Movie"},
			{"id":` + strconv.FormatInt(availableID, 10) + `,"title":"Available Movie"}
		]}`))
	}))
	defer tmdb.Close()

	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, discover.WithGeneralSettings(settingsRepo))

	resp, err := svc.DiscoverMovies(ctx, metadata.DiscoverMoviesOptions{Page: 1})
	if err != nil {
		t.Fatalf("DiscoverMovies() returned error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("DiscoverMovies() = %d results, want 1 (pending movie hidden)", len(resp.Results))
	}
	if resp.Results[0].ID != int(availableID) {
		t.Errorf("surviving result = %+v, want the available movie", resp.Results[0])
	}
}

func TestDiscoverMovies_HideBlocklistedFiltersOutBlocklistedTitles(t *testing.T) {
	mediaRepo, settingsRepo := newDiscoverTestDeps(t)
	ctx := context.Background()

	blocklistedID := uniqueTMDBID()
	normalID := blocklistedID + 1

	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, blocklistedID, nil, db.MediaStatusBlocklisted, db.MediaStatusBlocklisted); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	settings, err := settingsRepo.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	settings.HideBlocklisted = true
	if _, err := settingsRepo.UpdateGeneralSettings(ctx, *settings); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	t.Cleanup(func() {
		reset := *settings
		reset.HideBlocklisted = false
		_, _ = settingsRepo.UpdateGeneralSettings(context.Background(), reset)
	})

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":2,"results":[
			{"id":` + strconv.FormatInt(blocklistedID, 10) + `,"title":"Blocklisted Movie"},
			{"id":` + strconv.FormatInt(normalID, 10) + `,"title":"Untracked Movie"}
		]}`))
	}))
	defer tmdb.Close()

	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, discover.WithGeneralSettings(settingsRepo))

	resp, err := svc.DiscoverMovies(ctx, metadata.DiscoverMoviesOptions{Page: 1})
	if err != nil {
		t.Fatalf("DiscoverMovies() returned error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("DiscoverMovies() = %d results, want 1 (blocklisted movie hidden)", len(resp.Results))
	}
	if resp.Results[0].ID != int(normalID) {
		t.Errorf("surviving result = %+v, want the untracked movie", resp.Results[0])
	}
}

func TestDiscoverMovies_FiltersOffByDefault(t *testing.T) {
	mediaRepo, settingsRepo := newDiscoverTestDeps(t)
	ctx := context.Background()

	availableID := uniqueTMDBID()

	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, availableID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"total_results":1,"results":[
			{"id":` + strconv.FormatInt(availableID, 10) + `,"title":"Available Movie"}
		]}`))
	}))
	defer tmdb.Close()

	svc := discover.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, discover.WithGeneralSettings(settingsRepo))

	resp, err := svc.DiscoverMovies(ctx, metadata.DiscoverMoviesOptions{Page: 1})
	if err != nil {
		t.Fatalf("DiscoverMovies() returned error: %v", err)
	}
	if len(resp.Results) != 1 {
		t.Errorf("DiscoverMovies() = %d results, want 1 (no filters enabled by default)", len(resp.Results))
	}
}
