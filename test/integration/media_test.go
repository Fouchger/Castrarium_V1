//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newMediaTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *db.RequestRepository) {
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

	return db.NewUserRepository(pool), db.NewMediaRepository(pool), db.NewRequestRepository(pool)
}

func mustCreateTestUser(t *testing.T, users *db.UserRepository, label string) *db.User {
	t.Helper()
	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	user, err := users.CreateLocalUser(context.Background(), uniqueEmail(label), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	return user
}

func uniqueTMDBID() int64 {
	return time.Now().UnixNano()
}

func TestMediaRepository_CreateAndLookup(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	tmdbID := uniqueTMDBID()
	created, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, tmdbID, nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	if created.MediaType != db.MediaTypeMovie || created.TMDBID != tmdbID {
		t.Errorf("CreateMedia() = %+v, want movie/tmdbId=%d", created, tmdbID)
	}
	if created.Status != db.MediaStatusPending || created.Status4K != db.MediaStatusUnknown {
		t.Errorf("CreateMedia() statuses = %v/%v, want pending/unknown", created.Status, created.Status4K)
	}

	byID, err := mediaRepo.GetMediaByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetMediaByID() returned error: %v", err)
	}
	if byID.ID != created.ID {
		t.Errorf("GetMediaByID() = %+v, want id %d", byID, created.ID)
	}

	byTMDB, err := mediaRepo.GetMediaByTMDBID(ctx, tmdbID, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() returned error: %v", err)
	}
	if byTMDB.ID != created.ID {
		t.Errorf("GetMediaByTMDBID() = %+v, want id %d", byTMDB, created.ID)
	}

	// The same tmdbId as a *TV* show is a different Media row -- the unique index is on the pair.
	tvCreated, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, tmdbID, nil, db.MediaStatusUnknown, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() for the same tmdbId as a TV show returned error: %v", err)
	}
	if tvCreated.ID == created.ID {
		t.Error("CreateMedia() for (tmdbId, tv) returned the same row as (tmdbId, movie)")
	}
}

// #299: GetMediaByTVDBID is how internal/mediasync matches a Sonarr library entry against an
// existing Media row (Sonarr's own series resource has no reliable TMDB id).
func TestMediaRepository_GetMediaByTVDBID(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	tmdbID := uniqueTMDBID()
	tvdbID := uniqueTMDBID()
	created, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, tmdbID, &tvdbID, db.MediaStatusUnknown, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	byTVDB, err := mediaRepo.GetMediaByTVDBID(ctx, tvdbID)
	if err != nil {
		t.Fatalf("GetMediaByTVDBID() returned error: %v", err)
	}
	if byTVDB.ID != created.ID {
		t.Errorf("GetMediaByTVDBID() = %+v, want id %d", byTVDB, created.ID)
	}

	if _, err := mediaRepo.GetMediaByTVDBID(ctx, tvdbID+1); !errors.Is(err, db.ErrMediaNotFound) {
		t.Errorf("GetMediaByTVDBID() for an unused id = %v, want ErrMediaNotFound", err)
	}
}

func TestMediaRepository_DuplicateTMDBIDAndTypeRejected(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	tmdbID := uniqueTMDBID()
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, tmdbID, nil, db.MediaStatusUnknown, db.MediaStatusUnknown); err != nil {
		t.Fatalf("first CreateMedia() returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, tmdbID, nil, db.MediaStatusUnknown, db.MediaStatusUnknown); err == nil {
		t.Fatal("second CreateMedia() with the same (tmdbId, mediaType) succeeded, want a unique-constraint error")
	}
}

func TestMediaRepository_GetByID_NotFound(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	if _, err := mediaRepo.GetMediaByID(context.Background(), 999999999); !errors.Is(err, db.ErrMediaNotFound) {
		t.Fatalf("GetMediaByID() for a nonexistent id = %v, want ErrMediaNotFound", err)
	}
}

func TestMediaRepository_UpdateStatusAndServiceLink(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}

	updated, err := mediaRepo.UpdateMediaStatus(ctx, m.ID, db.MediaStatusAvailable, db.MediaStatusProcessing)
	if err != nil {
		t.Fatalf("UpdateMediaStatus() returned error: %v", err)
	}
	if updated.Status != db.MediaStatusAvailable || updated.Status4K != db.MediaStatusProcessing {
		t.Errorf("UpdateMediaStatus() = %v/%v, want available/processing", updated.Status, updated.Status4K)
	}

	serviceID := int64(7)
	externalID := int64(42)
	slug := "some-movie-slug"
	linked, err := mediaRepo.UpdateMediaServiceLink(ctx, m.ID, false, &serviceID, &externalID, &slug)
	if err != nil {
		t.Fatalf("UpdateMediaServiceLink() returned error: %v", err)
	}
	if linked.ServiceID == nil || *linked.ServiceID != serviceID {
		t.Errorf("ServiceID = %v, want %d", linked.ServiceID, serviceID)
	}
	if linked.ServiceID4K != nil {
		t.Errorf("ServiceID4K = %v, want nil (only the non-4k track was linked)", linked.ServiceID4K)
	}

	// Linking the 4K track separately must not disturb the non-4k columns just set.
	serviceID4K := int64(9)
	externalID4K := int64(43)
	slug4K := "some-movie-slug-4k"
	linked4K, err := mediaRepo.UpdateMediaServiceLink(ctx, m.ID, true, &serviceID4K, &externalID4K, &slug4K)
	if err != nil {
		t.Fatalf("UpdateMediaServiceLink() (4k) returned error: %v", err)
	}
	if linked4K.ServiceID == nil || *linked4K.ServiceID != serviceID {
		t.Errorf("ServiceID after linking 4k = %v, want unchanged %d", linked4K.ServiceID, serviceID)
	}
	if linked4K.ServiceID4K == nil || *linked4K.ServiceID4K != serviceID4K {
		t.Errorf("ServiceID4K = %v, want %d", linked4K.ServiceID4K, serviceID4K)
	}
}

func TestMediaRepository_DeleteCascadesSeasonsAndRequests(t *testing.T) {
	users, mediaRepo, requestRepo := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	season, err := mediaRepo.CreateSeason(ctx, m.ID, 1, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateSeason() returned error: %v", err)
	}
	requester := mustCreateTestUser(t, users, "media-cascade")
	req, err := requestRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID:       m.ID,
		RequestedByID: requester.ID,
		MediaType:     db.MediaTypeTV,
		Status:        db.MediaRequestStatusPending,
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}

	if err := mediaRepo.DeleteMedia(ctx, m.ID); err != nil {
		t.Fatalf("DeleteMedia() returned error: %v", err)
	}

	if _, err := mediaRepo.UpdateSeasonStatus(ctx, season.ID, db.MediaStatusAvailable, db.MediaStatusUnknown); !errors.Is(err, db.ErrSeasonNotFound) {
		t.Errorf("season survived its media's deletion: UpdateSeasonStatus() = %v, want ErrSeasonNotFound", err)
	}
	if _, err := requestRepo.GetMediaRequestByID(ctx, req.ID); !errors.Is(err, db.ErrMediaRequestNotFound) {
		t.Errorf("request survived its media's deletion: GetMediaRequestByID() = %v, want ErrMediaRequestNotFound", err)
	}
}

func TestMediaRepository_SeasonDuplicateNumberRejected(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	if _, err := mediaRepo.CreateSeason(ctx, m.ID, 1, db.MediaStatusUnknown, db.MediaStatusUnknown); err != nil {
		t.Fatalf("first CreateSeason() returned error: %v", err)
	}
	if _, err := mediaRepo.CreateSeason(ctx, m.ID, 1, db.MediaStatusUnknown, db.MediaStatusUnknown); err == nil {
		t.Fatal("second CreateSeason() with the same season number succeeded, want a unique-constraint error")
	}
}

func TestMediaRepository_SeasonsListedInOrder(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	for _, n := range []int{3, 1, 2} {
		if _, err := mediaRepo.CreateSeason(ctx, m.ID, n, db.MediaStatusUnknown, db.MediaStatusUnknown); err != nil {
			t.Fatalf("CreateSeason(%d) returned error: %v", n, err)
		}
	}

	seasons, err := mediaRepo.GetSeasonsByMediaID(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetSeasonsByMediaID() returned error: %v", err)
	}
	if len(seasons) != 3 {
		t.Fatalf("GetSeasonsByMediaID() = %d seasons, want 3", len(seasons))
	}
	for i, want := range []int{1, 2, 3} {
		if seasons[i].SeasonNumber != want {
			t.Errorf("seasons[%d].SeasonNumber = %d, want %d", i, seasons[i].SeasonNumber, want)
		}
	}
}

func TestRequestRepository_CreateAndLookup(t *testing.T) {
	users, mediaRepo, requestRepo := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	requester := mustCreateTestUser(t, users, "request-create")

	profileID := int64(3)
	req, err := requestRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID:       m.ID,
		RequestedByID: requester.ID,
		MediaType:     db.MediaTypeMovie,
		Status:        db.MediaRequestStatusPending,
		ProfileID:     &profileID,
		Tags:          []int64{10, 20},
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}
	if req.Status != db.MediaRequestStatusPending || len(req.Tags) != 2 {
		t.Errorf("CreateMediaRequest() = %+v, want pending status and 2 tags", req)
	}

	byID, err := requestRepo.GetMediaRequestByID(ctx, req.ID)
	if err != nil {
		t.Fatalf("GetMediaRequestByID() returned error: %v", err)
	}
	if byID.ID != req.ID {
		t.Errorf("GetMediaRequestByID() = %+v, want id %d", byID, req.ID)
	}

	byMedia, err := requestRepo.ListMediaRequestsByMediaID(ctx, m.ID)
	if err != nil {
		t.Fatalf("ListMediaRequestsByMediaID() returned error: %v", err)
	}
	if len(byMedia) != 1 || byMedia[0].ID != req.ID {
		t.Errorf("ListMediaRequestsByMediaID() = %+v, want exactly [%d]", byMedia, req.ID)
	}

	byUser, err := requestRepo.ListMediaRequestsByUserID(ctx, requester.ID)
	if err != nil {
		t.Fatalf("ListMediaRequestsByUserID() returned error: %v", err)
	}
	if len(byUser) != 1 || byUser[0].ID != req.ID {
		t.Errorf("ListMediaRequestsByUserID() = %+v, want exactly [%d]", byUser, req.ID)
	}
}

func TestRequestRepository_UpdateStatusSetsModifiedBy(t *testing.T) {
	users, mediaRepo, requestRepo := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	requester := mustCreateTestUser(t, users, "request-status-requester")
	admin := mustCreateTestUser(t, users, "request-status-admin")

	req, err := requestRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: m.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeMovie, Status: db.MediaRequestStatusPending,
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}

	updated, err := requestRepo.UpdateMediaRequestStatus(ctx, req.ID, db.MediaRequestStatusApproved, &admin.ID)
	if err != nil {
		t.Fatalf("UpdateMediaRequestStatus() returned error: %v", err)
	}
	if updated.Status != db.MediaRequestStatusApproved {
		t.Errorf("Status = %v, want approved", updated.Status)
	}
	if updated.ModifiedByID == nil || *updated.ModifiedByID != admin.ID {
		t.Errorf("ModifiedByID = %v, want %d", updated.ModifiedByID, admin.ID)
	}
}

func TestRequestRepository_DeleteCascadesSeasonRequests(t *testing.T) {
	users, mediaRepo, requestRepo := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	requester := mustCreateTestUser(t, users, "season-request-cascade")
	req, err := requestRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: m.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeTV, Status: db.MediaRequestStatusPending,
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}
	if _, err := requestRepo.CreateSeasonRequest(ctx, req.ID, 1, db.MediaRequestStatusPending); err != nil {
		t.Fatalf("CreateSeasonRequest() returned error: %v", err)
	}
	if _, err := requestRepo.CreateSeasonRequest(ctx, req.ID, 2, db.MediaRequestStatusPending); err != nil {
		t.Fatalf("CreateSeasonRequest() returned error: %v", err)
	}

	seasonRequests, err := requestRepo.ListSeasonRequestsByRequestID(ctx, req.ID)
	if err != nil {
		t.Fatalf("ListSeasonRequestsByRequestID() returned error: %v", err)
	}
	if len(seasonRequests) != 2 {
		t.Fatalf("ListSeasonRequestsByRequestID() = %d, want 2", len(seasonRequests))
	}

	if err := requestRepo.DeleteMediaRequest(ctx, req.ID); err != nil {
		t.Fatalf("DeleteMediaRequest() returned error: %v", err)
	}

	after, err := requestRepo.ListSeasonRequestsByRequestID(ctx, req.ID)
	if err != nil {
		t.Fatalf("ListSeasonRequestsByRequestID() after delete returned error: %v", err)
	}
	if len(after) != 0 {
		t.Errorf("season requests survived their request's deletion: got %d, want 0", len(after))
	}
}

func TestRequestRepository_SeasonRequestDuplicateNumberRejected(t *testing.T) {
	users, mediaRepo, requestRepo := newMediaTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, uniqueTMDBID(), nil, db.MediaStatusPending, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	requester := mustCreateTestUser(t, users, "season-request-duplicate")
	req, err := requestRepo.CreateMediaRequest(ctx, db.MediaRequest{
		MediaID: m.ID, RequestedByID: requester.ID, MediaType: db.MediaTypeTV, Status: db.MediaRequestStatusPending,
	})
	if err != nil {
		t.Fatalf("CreateMediaRequest() returned error: %v", err)
	}
	if _, err := requestRepo.CreateSeasonRequest(ctx, req.ID, 1, db.MediaRequestStatusPending); err != nil {
		t.Fatalf("first CreateSeasonRequest() returned error: %v", err)
	}
	if _, err := requestRepo.CreateSeasonRequest(ctx, req.ID, 1, db.MediaRequestStatusPending); err == nil {
		t.Fatal("second CreateSeasonRequest() with the same season number succeeded, want a unique-constraint error")
	}
}

func TestMediaRepository_GetMediaStatusBatch(t *testing.T) {
	_, mediaRepo, _ := newMediaTestDeps(t)
	ctx := context.Background()

	trackedMovie, untrackedMovie := uniqueTMDBID(), uniqueTMDBID()+1
	trackedTV := uniqueTMDBID() + 2
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, trackedMovie, nil, db.MediaStatusAvailable, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (movie) returned error: %v", err)
	}
	if _, err := mediaRepo.CreateMedia(ctx, db.MediaTypeTV, trackedTV, nil, db.MediaStatusPending, db.MediaStatusUnknown); err != nil {
		t.Fatalf("CreateMedia() (tv) returned error: %v", err)
	}

	movies, err := mediaRepo.GetMediaStatusBatch(ctx, db.MediaTypeMovie, []int64{trackedMovie, untrackedMovie})
	if err != nil {
		t.Fatalf("GetMediaStatusBatch() (movie) returned error: %v", err)
	}
	if got, want := movies[trackedMovie], db.MediaStatusAvailable; got != want {
		t.Errorf("movies[trackedMovie] = %v, want %v", got, want)
	}
	if _, ok := movies[untrackedMovie]; ok {
		t.Errorf("movies contains untrackedMovie %d, want it absent (not tracked)", untrackedMovie)
	}

	// A tv id looked up under MediaTypeMovie must not surface the tv row -- the pair is a
	// compound key, not just the tmdb id.
	tv, err := mediaRepo.GetMediaStatusBatch(ctx, db.MediaTypeTV, []int64{trackedTV, trackedMovie})
	if err != nil {
		t.Fatalf("GetMediaStatusBatch() (tv) returned error: %v", err)
	}
	if got, want := tv[trackedTV], db.MediaStatusPending; got != want {
		t.Errorf("tv[trackedTV] = %v, want %v", got, want)
	}
	if _, ok := tv[trackedMovie]; ok {
		t.Errorf("tv lookup contains trackedMovie's id %d, want it absent (wrong media type)", trackedMovie)
	}

	empty, err := mediaRepo.GetMediaStatusBatch(ctx, db.MediaTypeMovie, nil)
	if err != nil {
		t.Fatalf("GetMediaStatusBatch() (empty ids) returned error: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("GetMediaStatusBatch() (empty ids) = %v, want empty map, no query", empty)
	}
}
