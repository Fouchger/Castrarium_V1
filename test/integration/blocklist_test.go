//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/blocklist"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newBlocklistTestDeps(t *testing.T) (*db.UserRepository, *db.MediaRepository, *blocklist.Service) {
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
	media := db.NewMediaRepository(pool)
	svc := blocklist.NewService(db.NewBlocklistRepository(pool), media)
	return users, media, svc
}

func newBlocklistTestUser(t *testing.T, users *db.UserRepository, label string, permissions int64) *db.User {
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

func TestBlockUnblock_FullLifecycle(t *testing.T) {
	users, media, svc := newBlocklistTestDeps(t)
	ctx := context.Background()
	admin := newBlocklistTestUser(t, users, "blocklist-lifecycle-admin", int64(auth.PermissionManageBlocklist))
	tmdbID := uniqueTMDBID()
	title := "Some Blocked Movie"

	entry, err := svc.Block(ctx, admin, tmdbID, db.MediaTypeMovie, &title)
	if err != nil {
		t.Fatalf("Block() returned error: %v", err)
	}
	if entry.TMDBID != tmdbID || entry.BlockedByID != admin.ID {
		t.Errorf("Block() = %+v", entry)
	}

	got, err := media.GetMediaByTMDBID(ctx, tmdbID, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() returned error: %v", err)
	}
	if got.Status != db.MediaStatusBlocklisted || got.Status4K != db.MediaStatusBlocklisted {
		t.Errorf("Media status after Block() = %v/%v, want both Blocklisted", got.Status, got.Status4K)
	}

	entries, err := svc.List(ctx, admin)
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	var found bool
	for _, e := range entries {
		if e.TMDBID == tmdbID {
			found = true
		}
	}
	if !found {
		t.Error("List() did not include the just-blocked title")
	}

	if err := svc.Unblock(ctx, admin, tmdbID, db.MediaTypeMovie); err != nil {
		t.Fatalf("Unblock() returned error: %v", err)
	}

	gotAfterUnblock, err := media.GetMediaByTMDBID(ctx, tmdbID, db.MediaTypeMovie)
	if err != nil {
		t.Fatalf("GetMediaByTMDBID() after unblock returned error: %v", err)
	}
	if gotAfterUnblock.Status != db.MediaStatusUnknown || gotAfterUnblock.Status4K != db.MediaStatusUnknown {
		t.Errorf("Media status after Unblock() = %v/%v, want both Unknown", gotAfterUnblock.Status, gotAfterUnblock.Status4K)
	}

	if _, err := media.GetMediaByTMDBID(ctx, tmdbID, db.MediaTypeMovie); err != nil {
		t.Fatalf("GetMediaByTMDBID() after unblock returned error: %v, want the Media record preserved (not deleted)", err)
	}
}

func TestBlockUnblock_PermissionDenied(t *testing.T) {
	users, _, svc := newBlocklistTestDeps(t)
	ctx := context.Background()
	requester := newBlocklistTestUser(t, users, "blocklist-no-permission", 0)

	if _, err := svc.Block(ctx, requester, uniqueTMDBID(), db.MediaTypeMovie, nil); err != blocklist.ErrPermissionDenied {
		t.Errorf("Block() error = %v, want ErrPermissionDenied", err)
	}
	if _, err := svc.List(ctx, requester); err != blocklist.ErrPermissionDenied {
		t.Errorf("List() error = %v, want ErrPermissionDenied", err)
	}
}

func TestBlockUnblock_ViewBlocklistCanListButNotManage(t *testing.T) {
	users, _, svc := newBlocklistTestDeps(t)
	ctx := context.Background()
	viewer := newBlocklistTestUser(t, users, "blocklist-viewer", int64(auth.PermissionViewBlocklist))

	if _, err := svc.List(ctx, viewer); err != nil {
		t.Errorf("List() with ViewBlocklist returned error: %v, want success", err)
	}
	if _, err := svc.Block(ctx, viewer, uniqueTMDBID(), db.MediaTypeMovie, nil); err != blocklist.ErrPermissionDenied {
		t.Errorf("Block() with ViewBlocklist alone = %v, want ErrPermissionDenied", err)
	}
}

func TestBlock_AlreadyBlocklistedRejected(t *testing.T) {
	users, _, svc := newBlocklistTestDeps(t)
	ctx := context.Background()
	admin := newBlocklistTestUser(t, users, "blocklist-duplicate-admin", int64(auth.PermissionManageBlocklist))
	tmdbID := uniqueTMDBID()

	if _, err := svc.Block(ctx, admin, tmdbID, db.MediaTypeMovie, nil); err != nil {
		t.Fatalf("Block() returned error: %v", err)
	}
	if _, err := svc.Block(ctx, admin, tmdbID, db.MediaTypeMovie, nil); err != db.ErrAlreadyBlocklisted {
		t.Errorf("Block() on an already-blocked title = %v, want ErrAlreadyBlocklisted", err)
	}
}

func TestUnblock_NotBlocklistedReturnsNotFound(t *testing.T) {
	users, _, svc := newBlocklistTestDeps(t)
	ctx := context.Background()
	admin := newBlocklistTestUser(t, users, "blocklist-unblock-notfound-admin", int64(auth.PermissionManageBlocklist))

	if err := svc.Unblock(ctx, admin, uniqueTMDBID(), db.MediaTypeMovie); err != db.ErrBlocklistEntryNotFound {
		t.Errorf("Unblock() on a never-blocked title = %v, want ErrBlocklistEntryNotFound", err)
	}
}
