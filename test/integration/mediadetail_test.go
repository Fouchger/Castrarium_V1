//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/api"
	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/media"
	"github.com/Fouchger/Castrarium/internal/metadata"
	"github.com/Fouchger/Castrarium/internal/ratings"
)

func newMediaDetailTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *db.RequestRepository, *db.GeneralSettingsRepository) {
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

	return db.NewUserRepository(pool), db.NewMediaRepository(pool), db.NewRequestRepository(pool), db.NewGeneralSettingsRepository(pool)
}

// TestMediaDetailHandler_MovieAndTVUseCamelCaseJSON pins down a real bug: metadata.MovieDetail
// and metadata.TVShowDetail originally had no json tags at all, so GET /movie/{id} and GET
// /tv/{id} serialized their top-level fields as Go's default PascalCase ("TMDBID", "PosterPath",
// ...) while every nested field (cast, crew, genres, seasons) and every other endpoint in this
// API used camelCase -- unusable from a frontend expecting one consistent casing (#90).
func TestMediaDetailHandler_MovieAndTVUseCamelCaseJSON(t *testing.T) {
	users, svc, _ := newAuthTestDeps(t)
	_, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)

	email := uniqueEmail("detail-json-casing")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(context.Background(), email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/movie/77":
			_, _ = w.Write([]byte(`{
				"id": 77, "title": "Cased Movie", "overview": "ov", "poster_path": "/p.jpg",
				"credits": {"cast": [], "crew": []}, "videos": {"results": []}
			}`))
		case "/tv/88":
			_, _ = w.Write([]byte(`{
				"id": 88, "name": "Cased Show", "overview": "ov", "poster_path": "/p.jpg",
				"seasons": [{"season_number": 1, "episode_count": 10, "name": "Season 1", "poster_path": "/s1.jpg"}],
				"credits": {"cast": [], "crew": []}, "videos": {"results": []}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer tmdb.Close()

	mediaSvc := media.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, reqRepo, generalSettings)
	detailHandler := &api.MediaDetailHandler{Service: mediaSvc}
	authHandler := &api.AuthHandler{Auth: svc, Settings: generalSettings}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/local", authHandler.Login)
	mux.HandleFunc("GET /movie/{id}", api.RequireAuth(svc, detailHandler.Movie))
	mux.HandleFunc("GET /tv/{id}", api.RequireAuth(svc, detailHandler.TV))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New() returned error: %v", err)
	}
	client := srv.Client()
	client.Jar = jar

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "hunter22"})
	loginResp, err := client.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /auth/local status = %d, want 200", loginResp.StatusCode)
	}

	movieResp, err := client.Get(srv.URL + "/movie/77")
	if err != nil {
		t.Fatalf("GET /movie/77: %v", err)
	}
	defer movieResp.Body.Close()
	var movie map[string]any
	if err := json.NewDecoder(movieResp.Body).Decode(&movie); err != nil {
		t.Fatalf("decoding movie response: %v", err)
	}
	for _, key := range []string{"tmdbId", "title", "overview", "posterPath"} {
		if _, ok := movie[key]; !ok {
			t.Errorf("movie response missing camelCase key %q, got keys %v", key, movie)
		}
	}
	for _, key := range []string{"TMDBID", "Title", "PosterPath"} {
		if _, ok := movie[key]; ok {
			t.Errorf("movie response still has PascalCase key %q, got keys %v", key, movie)
		}
	}

	tvResp, err := client.Get(srv.URL + "/tv/88")
	if err != nil {
		t.Fatalf("GET /tv/88: %v", err)
	}
	defer tvResp.Body.Close()
	var tv map[string]any
	if err := json.NewDecoder(tvResp.Body).Decode(&tv); err != nil {
		t.Fatalf("decoding tv response: %v", err)
	}
	for _, key := range []string{"tmdbId", "name", "posterPath", "seasons"} {
		if _, ok := tv[key]; !ok {
			t.Errorf("tv response missing camelCase key %q, got keys %v", key, tv)
		}
	}
	seasons, ok := tv["seasons"].([]any)
	if !ok || len(seasons) != 1 {
		t.Fatalf("tv seasons = %v, want one season", tv["seasons"])
	}
	season, ok := seasons[0].(map[string]any)
	if !ok {
		t.Fatalf("season = %v, want an object", seasons[0])
	}
	for _, key := range []string{"seasonNumber", "episodeCount", "posterPath"} {
		if _, ok := season[key]; !ok {
			t.Errorf("season missing camelCase key %q, got keys %v", key, season)
		}
	}
	if _, ok := season["season_number"]; ok {
		t.Errorf("season still has snake_case key season_number, got keys %v", season)
	}
}

// TestMediaDetailHandler_TMDBStatusCoexistsWithCastrariumStatus pins down a real collision risk
// (#124): metadata.MovieDetail/TVShowDetail each gained their own TMDB-sourced "status" field
// (e.g. "Released", "Returning Series") for the detail page's info sidebar, the same name
// MovieDetailResponse/TVShowDetailResponse's own, pre-existing Status *db.MediaStatus field
// already uses with the same json:"status" tag. Since MovieDetailResponse embeds MovieDetail,
// a genuine same-name collision would have Go's encoding/json silently keep only the shallower,
// explicitly-declared field (Castrarium's own numeric status) and drop the embedded TMDB one
// entirely, with no compiler error. Named TMDBStatus/json:"tmdbStatus" specifically to avoid
// this; this test proves both actually appear, distinctly, in a real decoded response.
func TestMediaDetailHandler_TMDBStatusCoexistsWithCastrariumStatus(t *testing.T) {
	users, svc, _ := newAuthTestDeps(t)
	_, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("detail-tmdb-status")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	trackedID := uniqueTMDBID()
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": ` + strconv.FormatInt(trackedID, 10) + `, "title": "Status Movie", "status": "Released",
			"credits": {"cast": [], "crew": []}, "videos": {"results": []}
		}`))
	}))
	defer tmdb.Close()

	mediaSvc := media.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, reqRepo, generalSettings)
	detailHandler := &api.MediaDetailHandler{Service: mediaSvc}
	authHandler := &api.AuthHandler{Auth: svc, Settings: generalSettings}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/local", authHandler.Login)
	mux.HandleFunc("GET /movie/{id}", api.RequireAuth(svc, detailHandler.Movie))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New() returned error: %v", err)
	}
	client := srv.Client()
	client.Jar = jar

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "hunter22"})
	loginResp, err := client.Post(srv.URL+"/auth/local", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST /auth/local: %v", err)
	}
	loginResp.Body.Close()

	resp, err := client.Get(srv.URL + "/movie/" + strconv.FormatInt(trackedID, 10))
	if err != nil {
		t.Fatalf("GET /movie/%d: %v", trackedID, err)
	}
	defer resp.Body.Close()
	var movie map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&movie); err != nil {
		t.Fatalf("decoding movie response: %v", err)
	}

	gotStatus, ok := movie["status"].(float64)
	if !ok || db.MediaStatus(gotStatus) != db.MediaStatusAvailable {
		t.Errorf(`movie["status"] = %v, want Castrarium's own MediaStatusAvailable (%d)`, movie["status"], db.MediaStatusAvailable)
	}
	if movie["tmdbStatus"] != "Released" {
		t.Errorf(`movie["tmdbStatus"] = %v, want "Released" (TMDB's own status, must not be dropped by the "status" collision)`, movie["tmdbStatus"])
	}
}

func TestMediaService_GetMovieDetail_WithAndWithoutMediaRecord(t *testing.T) {
	_, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)
	ctx := context.Background()

	trackedID := uniqueTMDBID()
	untrackedID := trackedID + 1

	trackedMedia, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedID, nil, db.MediaStatusProcessing, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/movie/"):]
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":` + id + `,"title":"A Movie","credits":{"cast":[],"crew":[]},"videos":{"results":[]}}`))
	}))
	defer tmdb.Close()

	svc := media.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, reqRepo, generalSettings)

	tracked, err := svc.GetMovieDetail(ctx, int(trackedID), "")
	if err != nil {
		t.Fatalf("GetMovieDetail() (tracked) returned error: %v", err)
	}
	if tracked.Status == nil || *tracked.Status != db.MediaStatusProcessing {
		t.Errorf("tracked movie Status = %v, want processing", tracked.Status)
	}
	if tracked.MediaID == nil || *tracked.MediaID != trackedMedia.ID {
		t.Errorf("tracked movie MediaID = %v, want %d (#93 needs this for Report an Issue)", tracked.MediaID, trackedMedia.ID)
	}

	untracked, err := svc.GetMovieDetail(ctx, int(untrackedID), "")
	if err != nil {
		t.Fatalf("GetMovieDetail() (untracked) returned error: %v", err)
	}
	if untracked.Status != nil {
		t.Errorf("untracked movie Status = %v, want nil", untracked.Status)
	}
	if untracked.MediaID != nil {
		t.Errorf("untracked movie MediaID = %v, want nil", untracked.MediaID)
	}
}

func TestMediaService_GetMediaByID_IncludesRequestHistory(t *testing.T) {
	users, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	requester, err := users.CreateLocalUser(ctx, uniqueEmail("media-detail-requester"), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if _, err := reqRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: m.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeMovie, Status: db.MediaRequestStatusPending,
	}); err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}

	svc := media.NewService(nil, mediaRepo, reqRepo, generalSettings)
	view, err := svc.GetMediaByID(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMediaByID() returned error: %v", err)
	}
	if len(view.Requests) != 1 || view.Requests[0].RequestedByID != requester.ID {
		t.Errorf("GetMediaByID() requests = %+v, want 1 from requester %d", view.Requests, requester.ID)
	}
}

func TestMediaService_GetMediaByID_NotFound(t *testing.T) {
	_, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)
	svc := media.NewService(nil, mediaRepo, reqRepo, generalSettings)
	if _, err := svc.GetMediaByID(context.Background(), 999999999); !errors.Is(err, db.ErrMediaNotFound) {
		t.Fatalf("GetMediaByID() for a nonexistent id = %v, want db.ErrMediaNotFound", err)
	}
}

func TestMediaService_GetMediaStatusBatch(t *testing.T) {
	_, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)
	ctx := context.Background()

	trackedMovie, untrackedMovie := uniqueTMDBID(), uniqueTMDBID()+1
	trackedTV := uniqueTMDBID() + 2
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedMovie, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (movie) returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, trackedTV, nil, db.MediaStatusProcessing, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (tv) returned error: %v", err)
	}

	svc := media.NewService(nil, mediaRepo, reqRepo, generalSettings)
	resp, err := svc.GetMediaStatusBatch(ctx, []int64{trackedMovie, untrackedMovie}, []int64{trackedTV})
	if err != nil {
		t.Fatalf("GetMediaStatusBatch() returned error: %v", err)
	}
	if got, want := resp.Movie[trackedMovie], db.MediaStatusAvailable; got != want {
		t.Errorf("resp.Movie[trackedMovie] = %v, want %v", got, want)
	}
	if _, ok := resp.Movie[untrackedMovie]; ok {
		t.Errorf("resp.Movie contains untrackedMovie, want it absent")
	}
	if got, want := resp.TV[trackedTV], db.MediaStatusProcessing; got != want {
		t.Errorf("resp.TV[trackedTV] = %v, want %v", got, want)
	}
}

// TestMediaService_GetMovieDetail_RatingsAndPlexDeepLink proves #124's two optional Service
// behaviors actually flow through GetMovieDetail end to end: WithRatings populates Ratings from
// a real (fake) OMDB call keyed by the TMDB detail's own imdb_id, and WithPlexDeepLink populates
// PlexURL using FindRatingKey against a fake Plex server -- not just each piece's own isolated
// unit tests passing.
func TestMediaService_GetMovieDetail_RatingsAndPlexDeepLink(t *testing.T) {
	_, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": 603, "imdb_id": "tt0133093", "title": "The Matrix", "release_date": "1999-03-31",
			"credits": {"cast": [], "crew": []}, "videos": {"results": []}
		}`))
	}))
	defer tmdb.Close()

	omdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Query().Get("i"), "tt0133093"; got != want {
			t.Errorf("omdb i param = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response":"True","imdbID":"tt0133093","imdbRating":"8.7","imdbVotes":"2,000,000","Ratings":[{"Source":"Rotten Tomatoes","Value":"88%"}]}`))
	}))
	defer omdb.Close()
	ratingsSvc := ratings.NewServiceWithOMDBBaseURL(omdb.URL, "test-omdb-key")

	plex := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/library/sections":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[{"key":"1","title":"Movies","type":"movie","agent":"tv.plex.agents.movie"}]}}`))
		case "/library/sections/1/all":
			_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"12345","type":"movie","title":"The Matrix","Guid":[{"id":"tmdb://603"}]}]}}`))
		}
	}))
	defer plex.Close()

	svc := media.NewService(
		metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, reqRepo, generalSettings,
		media.WithRatings(ratingsSvc),
		media.WithPlexDeepLink(auth.NewPlexServerClient(plex.URL, "server-token"), "test-machine-id"),
	)

	resp, err := svc.GetMovieDetail(context.Background(), 603, "")
	if err != nil {
		t.Fatalf("GetMovieDetail() returned error: %v", err)
	}
	if resp.Ratings == nil || resp.Ratings.IMDB == nil || resp.Ratings.IMDB.Score != 8.7 {
		t.Errorf("Ratings = %+v", resp.Ratings)
	}
	if resp.Ratings.RT == nil || resp.Ratings.RT.CriticsScore != 88 {
		t.Errorf("Ratings.RT = %+v", resp.Ratings.RT)
	}
	wantPlexURL := "https://app.plex.tv/desktop#!/server/test-machine-id/details?key=%2Flibrary%2Fmetadata%2F12345"
	if resp.PlexURL != wantPlexURL {
		t.Errorf("PlexURL = %q, want %q", resp.PlexURL, wantPlexURL)
	}
}

// TestMediaService_GetTVShowDetail_SeasonStatuses pins down #143's per-season Status column
// (matching Seerr's TvRequestModal): a season tracked Available in the Season table takes
// precedence over an active request's season rows, an actively-requested season reports Pending,
// and a season with neither is simply absent from the map.
func TestMediaService_GetTVShowDetail_SeasonStatuses(t *testing.T) {
	users, mediaRepo, reqRepo, generalSettings := newMediaDetailTestDeps(t)
	ctx := context.Background()

	tmdbID := uniqueTMDBID()
	media_, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, tmdbID, nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	// Season 1: tracked Available directly on the Season table.
	if _, err := mediaRepo.CreateSeason(ctx, media_.ID, 1, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateSeason() returned error: %v", err)
	}

	email := uniqueEmail("tv-season-statuses")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	requester, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	// Season 2: an active (pending) request, no Season-table row at all.
	req, err := reqRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: media_.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeTV, Status: db.MediaRequestStatusPending,
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}
	if _, err := reqRepo.CreateSeasonRequest(ctx, req.ID, 2, db.MediaRequestStatusPending); err != nil {
		t.Fatalf("CreateSeasonRequest() returned error: %v", err)
	}
	// Season 3 is left with neither -- should be entirely absent from the map.

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": ` + strconv.FormatInt(tmdbID, 10) + `, "name": "Season Status Show",
			"seasons": [
				{"season_number": 1, "episode_count": 10, "name": "Season 1"},
				{"season_number": 2, "episode_count": 10, "name": "Season 2"},
				{"season_number": 3, "episode_count": 10, "name": "Season 3"}
			],
			"credits": {"cast": [], "crew": []}, "videos": {"results": []}
		}`))
	}))
	defer tmdb.Close()

	svc := media.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, reqRepo, generalSettings)

	resp, err := svc.GetTVShowDetail(ctx, int(tmdbID), "")
	if err != nil {
		t.Fatalf("GetTVShowDetail() returned error: %v", err)
	}

	if got := resp.SeasonStatuses[1]; got != db.MediaStatusAvailable {
		t.Errorf("SeasonStatuses[1] = %v, want MediaStatusAvailable (tracked on the Season table)", got)
	}
	if got := resp.SeasonStatuses[2]; got != db.MediaStatusPending {
		t.Errorf("SeasonStatuses[2] = %v, want MediaStatusPending (active request, no Season row)", got)
	}
	if _, ok := resp.SeasonStatuses[3]; ok {
		t.Errorf("SeasonStatuses[3] = %v, want absent (no request, no tracked availability)", resp.SeasonStatuses[3])
	}
}

// TestMediaRepository_CountMedia_RequestRepository_CountMediaRequests pins down #270's About tab
// stats: each count reflects an actual row inserted via the real repository, not a hardcoded or
// stale value.
func TestMediaRepository_CountMedia_RequestRepository_CountMediaRequests(t *testing.T) {
	users, mediaRepo, reqRepo, _ := newMediaDetailTestDeps(t)
	ctx := context.Background()

	before, err := mediaRepo.CountMedia(ctx)
	if err != nil {
		t.Fatalf("CountMedia() returned error: %v", err)
	}
	beforeRequests, err := reqRepo.CountMediaRequests(ctx)
	if err != nil {
		t.Fatalf("CountMediaRequests() returned error: %v", err)
	}

	tmdbID := uniqueTMDBID()
	media_, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, tmdbID, nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	email := uniqueEmail("about-stats")
	hash, err := auth.HashPassword("hunter22")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	requester, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if _, err := reqRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: media_.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeMovie, Status: db.MediaRequestStatusPending,
	}); err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}

	after, err := mediaRepo.CountMedia(ctx)
	if err != nil {
		t.Fatalf("CountMedia() after insert returned error: %v", err)
	}
	if after != before+1 {
		t.Errorf("CountMedia() = %d, want %d (before + 1)", after, before+1)
	}

	afterRequests, err := reqRepo.CountMediaRequests(ctx)
	if err != nil {
		t.Fatalf("CountMediaRequests() after insert returned error: %v", err)
	}
	if afterRequests != beforeRequests+1 {
		t.Errorf("CountMediaRequests() = %d, want %d (before + 1)", afterRequests, beforeRequests+1)
	}
}
