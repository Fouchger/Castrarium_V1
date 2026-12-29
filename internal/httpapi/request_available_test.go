package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
)

func requestServer(t *testing.T) (*Server, models.User) {
	t.Helper()
	s := signInServer(t)
	user, err := db.CreateUser(context.Background(), s.DB, models.User{Email: "a@x.test", Username: "a", UserType: 1, Permissions: models.PermissionAdmin})
	if err != nil {
		t.Fatal(err)
	}
	return s, user
}

// A movie the media server already has may not be requested again.
func TestRequestForAvailableMovieIsRefused(t *testing.T) {
	s, _ := requestServer(t)
	ctx := context.Background()
	if _, _, err := db.MarkMediaAvailable(ctx, s.DB, "movie", 5); err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/v1/request", strings.NewReader(`{"mediaType":"movie","mediaId":5}`))
	r.Header.Set("X-API-Key", "key")
	w := httptest.NewRecorder()
	auth.WithUser(s.DB, "key")(http.HandlerFunc(s.handleCreateRequest)).ServeHTTP(w, r)

	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "already available") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if n, err := db.CountMediaRequests(ctx, s.DB); err != nil || n != 0 {
		t.Fatalf("requests = %d, %v", n, err)
	}
}

// As upstream's sendToRadarr: a movie which became available before its
// approval was acted on completes the request and is not added or searched.
func TestApprovedAvailableMovieIsNotAdded(t *testing.T) {
	s, user := requestServer(t)
	ctx := context.Background()
	req, err := db.CreateRequest(ctx, s.DB, "movie", 6, nil, user.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.MarkMediaAvailable(ctx, s.DB, "movie", 6); err != nil {
		t.Fatal(err)
	}

	s.addApprovedMovieToLibrary(req)

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		got, err := db.GetRequestByID(ctx, s.DB, req.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == models.RequestStatusCompleted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("request status = %d", got.Status)
		}
	}
	if library, err := db.ListMovieLibrary(ctx, s.DB); err != nil || len(library) != 0 {
		t.Fatalf("library = %v, %v", library, err)
	}
}
