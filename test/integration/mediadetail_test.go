//go:build integration

package integration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/media"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

func newMediaDetailTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *db.RequestRepository) {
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

	return db.NewUserRepository(pool), db.NewMediaRepository(pool), db.NewRequestRepository(pool)
}

func TestMediaService_GetMovieDetail_WithAndWithoutMediaRecord(t *testing.T) {
	_, mediaRepo, reqRepo := newMediaDetailTestDeps(t)
	ctx := context.Background()

	trackedID := uniqueTMDBID()
	untrackedID := trackedID + 1

	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedID, nil, db.MediaStatusProcessing, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Path[len("/movie/"):]
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":` + id + `,"title":"A Movie","credits":{"cast":[],"crew":[]},"videos":{"results":[]}}`))
	}))
	defer tmdb.Close()

	svc := media.NewService(metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"), mediaRepo, reqRepo)

	tracked, err := svc.GetMovieDetail(ctx, int(trackedID), "")
	if err != nil {
		t.Fatalf("GetMovieDetail() (tracked) returned error: %v", err)
	}
	if tracked.Status == nil || *tracked.Status != db.MediaStatusProcessing {
		t.Errorf("tracked movie Status = %v, want processing", tracked.Status)
	}

	untracked, err := svc.GetMovieDetail(ctx, int(untrackedID), "")
	if err != nil {
		t.Fatalf("GetMovieDetail() (untracked) returned error: %v", err)
	}
	if untracked.Status != nil {
		t.Errorf("untracked movie Status = %v, want nil", untracked.Status)
	}
}

func TestMediaService_GetMediaByID_IncludesRequestHistory(t *testing.T) {
	users, mediaRepo, reqRepo := newMediaDetailTestDeps(t)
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

	svc := media.NewService(nil, mediaRepo, reqRepo)
	view, err := svc.GetMediaByID(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMediaByID() returned error: %v", err)
	}
	if len(view.Requests) != 1 || view.Requests[0].RequestedByID != requester.ID {
		t.Errorf("GetMediaByID() requests = %+v, want 1 from requester %d", view.Requests, requester.ID)
	}
}

func TestMediaService_GetMediaByID_NotFound(t *testing.T) {
	_, mediaRepo, reqRepo := newMediaDetailTestDeps(t)
	svc := media.NewService(nil, mediaRepo, reqRepo)
	if _, err := svc.GetMediaByID(context.Background(), 999999999); !errors.Is(err, db.ErrMediaNotFound) {
		t.Fatalf("GetMediaByID() for a nonexistent id = %v, want db.ErrMediaNotFound", err)
	}
}

func TestMediaService_GetMediaStatusBatch(t *testing.T) {
	_, mediaRepo, reqRepo := newMediaDetailTestDeps(t)
	ctx := context.Background()

	trackedMovie, untrackedMovie := uniqueTMDBID(), uniqueTMDBID()+1
	trackedTV := uniqueTMDBID() + 2
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedMovie, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (movie) returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, trackedTV, nil, db.MediaStatusProcessing, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (tv) returned error: %v", err)
	}

	svc := media.NewService(nil, mediaRepo, reqRepo)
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
