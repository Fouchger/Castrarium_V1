//go:build integration

package integration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/issues"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

func newIssueTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *issues.Service) {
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

	users := db.NewUserRepository(pool)
	mediaRepo := db.NewMediaRepository(pool)
	tmdbClient := metadata.NewTMDBClientWithBaseURL(newFakeTMDBServer(t).URL, "test-key")
	svc := issues.NewService(db.NewIssueRepository(pool), mediaRepo, users, tmdbClient)
	return users, mediaRepo, svc
}

// newFakeTMDBServer serves a minimal, always-404 TMDB stand-in -- good enough for the
// issue-workflow tests in this file, none of which assert on ViewIssues/ViewComments' TMDB-
// enriched Media field, only on the plain db.Issue fields.
func newFakeTMDBServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newIssueTestUser(t *testing.T, users *db.UserRepository, label string, permissions int64) *db.User {
	t.Helper()
	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	user, err := users.CreateLocalUser(context.Background(), uniqueEmail(label), hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if permissions != 0 {
		if user, err = users.UpdateUser(context.Background(), user.ID, nil, permissions); err != nil {
			t.Fatalf("UpdateUser() seeding permissions returned error: %v", err)
		}
	}
	return user
}

func TestIssueWorkflow_ReportCommentResolve(t *testing.T) {
	users, mediaRepo, svc := newIssueTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusAvailable, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	reporter := newIssueTestUser(t, users, "issue-reporter", int64(auth.PermissionCreateIssues))
	manager := newIssueTestUser(t, users, "issue-manager", int64(auth.PermissionManageIssues))
	stranger := newIssueTestUser(t, users, "issue-stranger", int64(auth.PermissionCreateIssues))

	issue, err := svc.ReportIssue(ctx, reporter, m.ID, db.IssueTypeAudio, 0, 0)
	if err != nil {
		t.Fatalf("ReportIssue() returned error: %v", err)
	}
	if issue.Status != db.IssueStatusOpen {
		t.Errorf("Status = %v, want open", issue.Status)
	}

	// The reporter can view and comment on their own issue.
	if _, err := svc.GetIssue(ctx, reporter, issue.ID); err != nil {
		t.Errorf("GetIssue() by the reporter returned error: %v", err)
	}
	if _, err := svc.AddComment(ctx, reporter, issue.ID, "It's the audio sync"); err != nil {
		t.Fatalf("AddComment() by the reporter returned error: %v", err)
	}

	// A stranger (no ManageIssues/ViewIssues, not the reporter) cannot view or comment.
	if _, err := svc.GetIssue(ctx, stranger, issue.ID); !errors.Is(err, issues.ErrPermissionDenied) {
		t.Errorf("GetIssue() by a stranger = %v, want ErrPermissionDenied", err)
	}
	if _, err := svc.AddComment(ctx, stranger, issue.ID, "butting in"); !errors.Is(err, issues.ErrPermissionDenied) {
		t.Errorf("AddComment() by a stranger = %v, want ErrPermissionDenied", err)
	}

	// The manager can view, comment, and resolve.
	if _, err := svc.AddComment(ctx, manager, issue.ID, "Looking into it"); err != nil {
		t.Fatalf("AddComment() by the manager returned error: %v", err)
	}
	resolved, err := svc.ResolveIssue(ctx, manager, issue.ID)
	if err != nil {
		t.Fatalf("ResolveIssue() returned error: %v", err)
	}
	if resolved.Status != db.IssueStatusResolved {
		t.Errorf("Status = %v, want resolved", resolved.Status)
	}
	if resolved.ModifiedByID == nil || *resolved.ModifiedByID != manager.ID {
		t.Errorf("ModifiedByID = %v, want %d", resolved.ModifiedByID, manager.ID)
	}

	comments, err := svc.ListComments(ctx, manager, issue.ID)
	if err != nil {
		t.Fatalf("ListComments() returned error: %v", err)
	}
	if len(comments) != 2 {
		t.Fatalf("ListComments() = %d, want 2", len(comments))
	}

	// The reporter still can't reopen (needs ManageIssues).
	if _, err := svc.ReopenIssue(ctx, reporter, issue.ID); !errors.Is(err, issues.ErrPermissionDenied) {
		t.Errorf("ReopenIssue() by the reporter = %v, want ErrPermissionDenied", err)
	}
	reopened, err := svc.ReopenIssue(ctx, manager, issue.ID)
	if err != nil {
		t.Fatalf("ReopenIssue() by the manager returned error: %v", err)
	}
	if reopened.Status != db.IssueStatusOpen {
		t.Errorf("Status = %v, want open", reopened.Status)
	}
}

func TestReportIssue_NoPermissionDenied(t *testing.T) {
	users, mediaRepo, svc := newIssueTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusAvailable, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	noPermission := newIssueTestUser(t, users, "issue-no-permission", 0)

	if _, err := svc.ReportIssue(ctx, noPermission, m.ID, db.IssueTypeVideo, 0, 0); !errors.Is(err, issues.ErrPermissionDenied) {
		t.Fatalf("ReportIssue() without permission = %v, want ErrPermissionDenied", err)
	}
}

func TestListIssues_OwnVsAll(t *testing.T) {
	users, mediaRepo, svc := newIssueTestDeps(t)
	ctx := context.Background()

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, uniqueTMDBID(), nil, db.MediaStatusAvailable, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	userA := newIssueTestUser(t, users, "issue-list-a", int64(auth.PermissionCreateIssues))
	userB := newIssueTestUser(t, users, "issue-list-b", int64(auth.PermissionCreateIssues))
	manager := newIssueTestUser(t, users, "issue-list-manager", int64(auth.PermissionManageIssues))

	if _, err := svc.ReportIssue(ctx, userA, m.ID, db.IssueTypeOther, 0, 0); err != nil {
		t.Fatalf("ReportIssue() (userA) returned error: %v", err)
	}
	if _, err := svc.ReportIssue(ctx, userB, m.ID, db.IssueTypeOther, 0, 0); err != nil {
		t.Fatalf("ReportIssue() (userB) returned error: %v", err)
	}

	ownList, err := svc.ListIssues(ctx, userA)
	if err != nil {
		t.Fatalf("ListIssues() (userA) returned error: %v", err)
	}
	for _, issue := range ownList {
		if issue.CreatedByID != userA.ID {
			t.Errorf("ListIssues() for userA included issue created by %d", issue.CreatedByID)
		}
	}

	allList, err := svc.ListIssues(ctx, manager)
	if err != nil {
		t.Fatalf("ListIssues() (manager) returned error: %v", err)
	}
	if len(allList) < 2 {
		t.Errorf("ListIssues() (manager) = %d, want at least 2 (both users' reports)", len(allList))
	}
}

// TestViewIssuesAndComments_Enriches pins down #93's enrichment: a list UI needs the underlying
// title/poster and the reporter/commenter's display name without a fan-out of its own per-row
// calls.
func TestViewIssuesAndComments_Enriches(t *testing.T) {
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

	tmdbID := uniqueTMDBID()
	tmdbIDStr := strconv.FormatInt(tmdbID, 10)
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/movie/"+tmdbIDStr {
			_, _ = w.Write([]byte(`{"id":` + tmdbIDStr + `,"title":"Issue Test Movie"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer tmdb.Close()

	users := db.NewUserRepository(pool)
	mediaRepo := db.NewMediaRepository(pool)
	svc := issues.NewService(db.NewIssueRepository(pool), mediaRepo, users, metadata.NewTMDBClientWithBaseURL(tmdb.URL, "test-key"))

	m, err := mediaRepo.CreateMedia(ctx, db.MediaTypeMovie, tmdbID, nil, db.MediaStatusAvailable, db.MediaStatusUnknown)
	if err != nil {
		t.Fatalf("CreateMedia() returned error: %v", err)
	}
	reporter := newIssueTestUser(t, users, "issue-view-reporter", int64(auth.PermissionCreateIssues))
	manager := newIssueTestUser(t, users, "issue-view-manager", int64(auth.PermissionManageIssues))

	issue, err := svc.ReportIssue(ctx, reporter, m.ID, db.IssueTypeVideo, 0, 0)
	if err != nil {
		t.Fatalf("ReportIssue() returned error: %v", err)
	}
	resolved, err := svc.ResolveIssue(ctx, manager, issue.ID)
	if err != nil {
		t.Fatalf("ResolveIssue() returned error: %v", err)
	}
	comment, err := svc.AddComment(ctx, reporter, issue.ID, "still broken")
	if err != nil {
		t.Fatalf("AddComment() returned error: %v", err)
	}

	views, err := svc.ViewIssues(ctx, []*db.Issue{resolved})
	if err != nil {
		t.Fatalf("ViewIssues() returned error: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("ViewIssues() = %d views, want 1", len(views))
	}
	if views[0].Media.Title != "Issue Test Movie" {
		t.Errorf("ViewIssues() Media.Title = %q, want %q", views[0].Media.Title, "Issue Test Movie")
	}
	if views[0].ReportedBy.ID != reporter.ID {
		t.Errorf("ViewIssues() ReportedBy = %+v, want reporter %d", views[0].ReportedBy, reporter.ID)
	}
	if views[0].ModifiedBy == nil || views[0].ModifiedBy.ID != manager.ID {
		t.Errorf("ViewIssues() ModifiedBy = %v, want manager %d", views[0].ModifiedBy, manager.ID)
	}

	commentViews, err := svc.ViewComments(ctx, []*db.IssueComment{comment})
	if err != nil {
		t.Fatalf("ViewComments() returned error: %v", err)
	}
	if len(commentViews) != 1 || commentViews[0].User.ID != reporter.ID {
		t.Errorf("ViewComments() = %+v, want 1 comment from reporter %d", commentViews, reporter.ID)
	}
}
