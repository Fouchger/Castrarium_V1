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
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

// newUserManagementTestDeps is like newPlexTestDeps/newJellyfinTestDeps: admin-managed account
// rules (#29) hinge on id 1 being "the owner", which is only deterministic against a genuinely
// empty table -- see those helpers' own comments for why truncating here is safe.
func newUserManagementTestDeps(t *testing.T, opts ...auth.Option) (*db.UserRepository, *auth.Service) {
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

	if _, err := pool.Exec(ctx, "TRUNCATE TABLE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating users table: %v", err)
	}

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	return users, auth.NewService(users, sessions, opts...)
}

// createRawUser creates a user directly (bypassing auth.Service.CreateUser -- not every test
// here wants an account at the default zero permissions, or wants to assert anything about
// CreateUser itself).
func createRawUser(t *testing.T, users *db.UserRepository, email string, permissions int64) *db.User {
	t.Helper()
	ctx := context.Background()
	hash, err := auth.HashPassword("whatever-password-1")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	user, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if permissions != 0 {
		if user, err = users.UpdateUser(ctx, user.ID, nil, permissions); err != nil {
			t.Fatalf("UpdateUser() seeding permissions returned error: %v", err)
		}
	}
	return user
}

// newUserManagementTestDepsWithDefaultPermissions is newUserManagementTestDeps plus a
// GeneralSettingsRepository seeded with the given default permissions and wired into the
// returned auth.Service via WithGeneralSettings (#125) -- its own helper since most tests in this
// file don't care about this setting at all and newUserManagementTestDeps's signature (used 15+
// times already) shouldn't grow a rarely-needed return value for their sake.
func newUserManagementTestDepsWithDefaultPermissions(t *testing.T, defaultPermissions int64) (*db.UserRepository, *auth.Service) {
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
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncating users table: %v", err)
	}

	generalSettings := db.NewGeneralSettingsRepository(pool)
	current, err := generalSettings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	current.DefaultPermissions = defaultPermissions
	if _, err := generalSettings.UpdateGeneralSettings(ctx, *current); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	return users, auth.NewService(users, sessions, auth.WithGeneralSettings(generalSettings))
}

func TestCreateUser_UsesConfiguredDefaultPermissions(t *testing.T) {
	_, svc := newUserManagementTestDepsWithDefaultPermissions(t, int64(auth.PermissionRequest))
	ctx := context.Background()

	user, _, err := svc.CreateUser(ctx, uniqueEmail("create-default-perms"), "", "a-strong-password-1")
	if err != nil {
		t.Fatalf("CreateUser() returned error: %v", err)
	}
	if user.Permissions != int64(auth.PermissionRequest) {
		t.Errorf("new user Permissions = %d, want %d (the configured default)", user.Permissions, auth.PermissionRequest)
	}
}

func TestCreateUser_ExplicitPasswordAllowsImmediateLogin(t *testing.T) {
	_, svc := newUserManagementTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("create-explicit-password")
	user, generated, err := svc.CreateUser(ctx, email, "", "a-strong-password-1")
	if err != nil {
		t.Fatalf("CreateUser() returned error: %v", err)
	}
	if generated != "" {
		t.Errorf("CreateUser() with an explicit password also generated one: %q", generated)
	}
	if user.Permissions != 0 {
		t.Errorf("new user Permissions = %d, want 0 (grant separately via UpdateUser)", user.Permissions)
	}

	if _, _, err := svc.Login(ctx, email, "a-strong-password-1", "127.0.0.1"); err != nil {
		t.Errorf("Login() with the password CreateUser was given returned error: %v", err)
	}
}

func TestCreateUser_NoPasswordGeneratesAndEmailsOne(t *testing.T) {
	sender := &capturingEmailSender{}
	_, svc := newUserManagementTestDeps(t, auth.WithEmailSender(sender), auth.WithAppURL("https://castrarium.example"))
	ctx := context.Background()

	email := uniqueEmail("create-generated-password")
	user, generated, err := svc.CreateUser(ctx, email, "newuser", "")
	if err != nil {
		t.Fatalf("CreateUser() returned error: %v", err)
	}
	if generated == "" {
		t.Fatal("CreateUser() with no password supplied didn't generate one")
	}
	if user.Username == nil || *user.Username != "newuser" {
		t.Errorf("Username = %v, want \"newuser\"", user.Username)
	}
	if sender.lastTo != email {
		t.Errorf("email was sent to %q, want %q", sender.lastTo, email)
	}
	if !contains(sender.lastBody, generated) {
		t.Error("the emailed body doesn't contain the generated password")
	}

	if _, _, err := svc.Login(ctx, email, generated, "127.0.0.1"); err != nil {
		t.Errorf("Login() with the generated/emailed password returned error: %v", err)
	}
}

func contains(haystack, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) &&
		func() bool {
			for i := 0; i+len(needle) <= len(haystack); i++ {
				if haystack[i:i+len(needle)] == needle {
					return true
				}
			}
			return false
		}()
}

func TestCreateUser_DuplicateEmailConflicts(t *testing.T) {
	_, svc := newUserManagementTestDeps(t)
	ctx := context.Background()

	email := uniqueEmail("create-duplicate")
	if _, _, err := svc.CreateUser(ctx, email, "", "password-one-1"); err != nil {
		t.Fatalf("first CreateUser() returned error: %v", err)
	}
	if _, _, err := svc.CreateUser(ctx, email, "", "password-two-2"); !errors.Is(err, auth.ErrUserAlreadyExists) {
		t.Fatalf("second CreateUser() with the same email = %v, want ErrUserAlreadyExists", err)
	}
}

func TestUpdateUser_OwnerCanGrantAdmin(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	target := createRawUser(t, users, uniqueEmail("promotee"), 0)

	adminPerms := int64(auth.PermissionAdmin)
	updated, err := svc.UpdateUser(context.Background(), owner.ID, target.ID, nil, &adminPerms)
	if err != nil {
		t.Fatalf("UpdateUser() returned error: %v", err)
	}
	if updated.Permissions != adminPerms {
		t.Errorf("Permissions = %d, want %d", updated.Permissions, adminPerms)
	}
}

func TestUpdateUser_NonOwnerCannotGrantAdmin(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	_ = createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	nonOwnerAdmin := createRawUser(t, users, uniqueEmail("non-owner-admin"), int64(auth.PermissionAdmin))
	target := createRawUser(t, users, uniqueEmail("target"), 0)

	adminPerms := int64(auth.PermissionAdmin)
	_, err := svc.UpdateUser(context.Background(), nonOwnerAdmin.ID, target.ID, nil, &adminPerms)
	if !errors.Is(err, auth.ErrCannotGrantAdmin) {
		t.Fatalf("UpdateUser() granting admin as a non-owner = %v, want ErrCannotGrantAdmin", err)
	}
}

func TestUpdateUser_NonOwnerAdminCannotModifyDifferentAdmin(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	_ = createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	adminOne := createRawUser(t, users, uniqueEmail("admin-one"), int64(auth.PermissionAdmin))
	adminTwo := createRawUser(t, users, uniqueEmail("admin-two"), int64(auth.PermissionAdmin))

	newUsername := "renamed"
	_, err := svc.UpdateUser(context.Background(), adminOne.ID, adminTwo.ID, &newUsername, nil)
	if !errors.Is(err, auth.ErrCannotModifyUser) {
		t.Fatalf("UpdateUser() of a different admin by a non-owner admin = %v, want ErrCannotModifyUser", err)
	}
}

func TestUpdateUser_AdminCanModifyOwnUsername(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	_ = createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	admin := createRawUser(t, users, uniqueEmail("self-editing-admin"), int64(auth.PermissionAdmin))

	newUsername := "my-new-name"
	updated, err := svc.UpdateUser(context.Background(), admin.ID, admin.ID, &newUsername, nil)
	if err != nil {
		t.Fatalf("UpdateUser() of their own username returned error: %v", err)
	}
	if updated.Username == nil || *updated.Username != newUsername {
		t.Errorf("Username = %v, want %q", updated.Username, newUsername)
	}
}

func TestUpdateUser_OnlyOwnerCanModifyOwnerRecord(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	other := createRawUser(t, users, uniqueEmail("other"), int64(auth.PermissionManageUsers))

	newUsername := "hijacked"
	_, err := svc.UpdateUser(context.Background(), other.ID, owner.ID, &newUsername, nil)
	if !errors.Is(err, auth.ErrCannotModifyUser) {
		t.Fatalf("UpdateUser() of the owner's record by someone else = %v, want ErrCannotModifyUser", err)
	}

	ownerNewUsername := "owner-renamed"
	updated, err := svc.UpdateUser(context.Background(), owner.ID, owner.ID, &ownerNewUsername, nil)
	if err != nil {
		t.Fatalf("UpdateUser() of the owner's own record by the owner returned error: %v", err)
	}
	if updated.Username == nil || *updated.Username != ownerNewUsername {
		t.Errorf("Username = %v, want %q", updated.Username, ownerNewUsername)
	}
}

func TestUpdateUser_NoOneCanChangeTheirOwnPermissions(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1

	// Even the owner cannot change their *own* permission level through this call -- a
	// deliberately ported anti-self-lockout/anti-self-escalation rule, not an oversight.
	newPerms := int64(auth.PermissionManageUsers)
	_, err := svc.UpdateUser(context.Background(), owner.ID, owner.ID, nil, &newPerms)
	if !errors.Is(err, auth.ErrCannotModifyUser) {
		t.Fatalf("UpdateUser() of the owner's own permissions by the owner = %v, want ErrCannotModifyUser", err)
	}
}

func TestUpdateUser_TargetNotFound(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1

	_, err := svc.UpdateUser(context.Background(), owner.ID, 999999, nil, nil)
	if !errors.Is(err, db.ErrUserNotFound) {
		t.Fatalf("UpdateUser() of a nonexistent id = %v, want db.ErrUserNotFound", err)
	}
}

func TestUpdateUsersPermissions_BulkGrantByOwner(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	userA := createRawUser(t, users, uniqueEmail("bulk-a"), 0)
	userB := createRawUser(t, users, uniqueEmail("bulk-b"), 0)

	updated, err := svc.UpdateUsersPermissions(context.Background(), owner.ID, []int64{userA.ID, userB.ID}, int64(auth.PermissionManageUsers))
	if err != nil {
		t.Fatalf("UpdateUsersPermissions() returned error: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("UpdateUsersPermissions() updated %d users, want 2", len(updated))
	}
	for _, u := range updated {
		if u.Permissions != int64(auth.PermissionManageUsers) {
			t.Errorf("user %d Permissions = %d, want %d", u.ID, u.Permissions, auth.PermissionManageUsers)
		}
	}
}

func TestUpdateUsersPermissions_NonOwnerCannotGrantAdmin(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	_ = createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	nonOwnerAdmin := createRawUser(t, users, uniqueEmail("bulk-non-owner-admin"), int64(auth.PermissionAdmin))
	target := createRawUser(t, users, uniqueEmail("bulk-target"), 0)

	_, err := svc.UpdateUsersPermissions(context.Background(), nonOwnerAdmin.ID, []int64{target.ID}, int64(auth.PermissionAdmin))
	if !errors.Is(err, auth.ErrCannotGrantAdmin) {
		t.Fatalf("UpdateUsersPermissions() granting admin as a non-owner = %v, want ErrCannotGrantAdmin", err)
	}
}

func TestUpdateUsersPermissions_SilentlySkipsOwnerIDForNonOwner(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	nonOwnerAdmin := createRawUser(t, users, uniqueEmail("bulk-requester"), int64(auth.PermissionAdmin))

	updated, err := svc.UpdateUsersPermissions(context.Background(), nonOwnerAdmin.ID, []int64{owner.ID, nonOwnerAdmin.ID}, int64(auth.PermissionManageUsers))
	if err != nil {
		t.Fatalf("UpdateUsersPermissions() returned error: %v", err)
	}
	// The owner's id was filtered out before lookup, and the requester's own id is skipped by
	// canModifyUser/self-id logic inside the loop -- nothing should have been updated.
	if len(updated) != 0 {
		t.Fatalf("UpdateUsersPermissions() updated %d users, want 0 (owner id filtered, self id skipped)", len(updated))
	}

	reloaded, err := users.GetByID(context.Background(), owner.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloaded.Permissions != 0 {
		t.Errorf("owner Permissions = %d, want unchanged (0)", reloaded.Permissions)
	}
}

func TestDeleteUser_OwnerCannotBeDeleted(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1

	_, err := svc.DeleteUser(context.Background(), owner.ID, owner.ID)
	if !errors.Is(err, auth.ErrOwnerCannotBeDeleted) {
		t.Fatalf("DeleteUser() of the owner = %v, want ErrOwnerCannotBeDeleted", err)
	}
}

func TestDeleteUser_NonOwnerCannotDeleteAdmin(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	_ = createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	nonOwnerAdmin := createRawUser(t, users, uniqueEmail("delete-requester"), int64(auth.PermissionAdmin))
	otherAdmin := createRawUser(t, users, uniqueEmail("delete-target-admin"), int64(auth.PermissionAdmin))

	_, err := svc.DeleteUser(context.Background(), nonOwnerAdmin.ID, otherAdmin.ID)
	if !errors.Is(err, auth.ErrCannotDeleteAdmin) {
		t.Fatalf("DeleteUser() of an admin by a non-owner = %v, want ErrCannotDeleteAdmin", err)
	}
}

func TestDeleteUser_OwnerCanDeleteAdmin(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1
	target := createRawUser(t, users, uniqueEmail("delete-target"), int64(auth.PermissionAdmin))

	deleted, err := svc.DeleteUser(context.Background(), owner.ID, target.ID)
	if err != nil {
		t.Fatalf("DeleteUser() returned error: %v", err)
	}
	if deleted.ID != target.ID {
		t.Errorf("DeleteUser() returned user %d, want %d", deleted.ID, target.ID)
	}
	if _, err := users.GetByID(context.Background(), target.ID); !errors.Is(err, db.ErrUserNotFound) {
		t.Errorf("GetByID() after delete = %v, want db.ErrUserNotFound", err)
	}
}

func TestDeleteUser_NotFound(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	owner := createRawUser(t, users, uniqueEmail("owner"), 0) // id 1

	_, err := svc.DeleteUser(context.Background(), owner.ID, 999999)
	if !errors.Is(err, db.ErrUserNotFound) {
		t.Fatalf("DeleteUser() of a nonexistent id = %v, want db.ErrUserNotFound", err)
	}
}

// fakePlexImportServer is a minimal, self-contained fake Plex.tv for ImportFromPlex -- separate
// from plex_login_test.go's fakePlexServer, which has no way to attach an email/username to a
// shared-access user (its fixture shape only tracks id->machineIdentifier for the login-time
// access check, not a full user list).
type fakePlexImportServer struct {
	*httptest.Server
	users []fakePlexServerUser
}

type fakePlexServerUser struct {
	id        int
	email     string
	username  string
	machineID string
}

func newFakePlexImportServer(t *testing.T, users []fakePlexServerUser) *fakePlexImportServer {
	t.Helper()
	f := &fakePlexImportServer{users: users}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/users" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out := `<?xml version="1.0"?><MediaContainer>`
		for _, u := range f.users {
			out += `<User id="` + itoa(u.id) + `" email="` + u.email + `" username="` + u.username + `">` +
				`<Server machineIdentifier="` + u.machineID + `"/></User>`
		}
		out += `</MediaContainer>`
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(out))
	}))
	t.Cleanup(f.Server.Close)
	return f
}

func TestImportFromPlex_CreatesAndLinksAccounts(t *testing.T) {
	// The fake server's URL (needed as a Service-construction-time option) is only known once
	// it's started, so set up the DB and seed data first, then build the real Service afterward
	// via newUserManagementTestDepsReusing.
	users, _ := newUserManagementTestDeps(t)
	ctx := context.Background()

	const machineID = "test-machine-id"
	ownerEmail := uniqueEmail("plex-import-owner")
	owner := createRawUser(t, users, ownerEmail, int64(auth.PermissionAdmin)) // id 1
	if err := users.UpdatePlexToken(ctx, owner.ID, "", "owner-plex-token", ""); err != nil {
		t.Fatalf("UpdatePlexToken() seeding owner token returned error: %v", err)
	}

	// A pre-existing local account that import should promote, matched by email (not yet
	// linked by Plex id).
	promoteeEmail := uniqueEmail("plex-import-promotee")
	promotee := createRawUser(t, users, promoteeEmail, 0)

	fixture := []fakePlexServerUser{
		{id: 2001, email: promoteeEmail, username: "promotee", machineID: machineID},
		{id: 2002, email: uniqueEmail("plex-import-new"), username: "newperson", machineID: machineID},
		{id: 2003, email: uniqueEmail("plex-import-no-access"), username: "noaccess", machineID: "a-different-machine"},
	}
	plex := newFakePlexImportServer(t, fixture)

	_, svc := newUserManagementTestDepsReusing(t, users, auth.WithPlexBaseURL(plex.URL))

	created, linked, err := svc.ImportFromPlex(ctx, nil, machineID)
	if err != nil {
		t.Fatalf("ImportFromPlex() returned error: %v", err)
	}

	if linked != 1 {
		t.Errorf("linked = %d, want 1 (the promoted account)", linked)
	}
	if len(created) != 1 {
		t.Fatalf("created = %d users, want 1", len(created))
	}
	if created[0].Email != fixture[1].email {
		t.Errorf("created user email = %q, want %q", created[0].Email, fixture[1].email)
	}

	reloadedPromotee, err := users.GetByID(ctx, promotee.ID)
	if err != nil {
		t.Fatalf("GetByID() returned error: %v", err)
	}
	if reloadedPromotee.UserType != db.UserTypePlex {
		t.Errorf("promoted user UserType = %q, want %q", reloadedPromotee.UserType, db.UserTypePlex)
	}
	if reloadedPromotee.PlexID == nil || *reloadedPromotee.PlexID != "2001" {
		t.Errorf("promoted user PlexID = %v, want \"2001\"", reloadedPromotee.PlexID)
	}

	if _, err := users.GetByEmail(ctx, fixture[2].email); !errors.Is(err, db.ErrUserNotFound) {
		t.Errorf("the no-server-access account was imported anyway: err = %v", err)
	}
}

func TestImportFromPlex_UsesConfiguredDefaultPermissions(t *testing.T) {
	users, _ := newUserManagementTestDeps(t)
	ctx := context.Background()

	const machineID = "test-machine-id-default-perms"
	owner := createRawUser(t, users, uniqueEmail("plex-import-defperm-owner"), int64(auth.PermissionAdmin)) // id 1
	if err := users.UpdatePlexToken(ctx, owner.ID, "", "owner-plex-token", ""); err != nil {
		t.Fatalf("UpdatePlexToken() seeding owner token returned error: %v", err)
	}

	newEmail := uniqueEmail("plex-import-defperm-new")
	plex := newFakePlexImportServer(t, []fakePlexServerUser{
		{id: 3001, email: newEmail, username: "newperson", machineID: machineID},
	})

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)
	generalSettings := db.NewGeneralSettingsRepository(pool)
	current, err := generalSettings.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	current.DefaultPermissions = int64(auth.PermissionRequest)
	if _, err := generalSettings.UpdateGeneralSettings(ctx, *current); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}

	_, svc := newUserManagementTestDepsReusing(t, users, auth.WithPlexBaseURL(plex.URL), auth.WithGeneralSettings(generalSettings))

	created, _, err := svc.ImportFromPlex(ctx, nil, machineID)
	if err != nil {
		t.Fatalf("ImportFromPlex() returned error: %v", err)
	}
	if len(created) != 1 {
		t.Fatalf("created = %d users, want 1", len(created))
	}
	if created[0].Permissions != int64(auth.PermissionRequest) {
		t.Errorf("imported user Permissions = %d, want %d (the configured default)", created[0].Permissions, auth.PermissionRequest)
	}
}

// newUserManagementTestDepsReusing rebuilds a Service against the same already-connected
// UserRepository (and a fresh session store), for a test that needs a fake server's URL -- only
// known after the server starts -- as a Service-construction-time option.
func newUserManagementTestDepsReusing(t *testing.T, users *db.UserRepository, opts ...auth.Option) (*db.UserRepository, *auth.Service) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	return users, auth.NewService(users, sessions, opts...)
}

func TestImportFromJellyfin_CreatesOnlyRequestedUsers(t *testing.T) {
	users, _ := newUserManagementTestDeps(t)
	ctx := context.Background()

	ownerEmail := uniqueEmail("jellyfin-import-owner")
	owner := createRawUser(t, users, ownerEmail, int64(auth.PermissionAdmin)) // id 1
	if err := users.UpdateJellyfinToken(ctx, owner.ID, "owner-device-id", "owner-api-token", ""); err != nil {
		t.Fatalf("UpdateJellyfinToken() seeding owner credentials returned error: %v", err)
	}

	jellyfin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Users" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"Id":"jf-1","Name":"alice","Policy":{"IsAdministrator":false}},
			{"Id":"jf-2","Name":"bob","Policy":{"IsAdministrator":false}},
			{"Id":"jf-3","Name":"carol","Policy":{"IsAdministrator":true}}
		]`))
	}))
	t.Cleanup(jellyfin.Close)

	_, svc := newUserManagementTestDepsReusing(t, users)
	serverCfg := auth.JellyfinServerConfig{BaseURLOverride: jellyfin.URL}

	// Only request jf-1 and jf-3 -- jf-2 ("bob") must not be imported.
	created, err := svc.ImportFromJellyfin(ctx, []string{"jf-1", "jf-3"}, serverCfg)
	if err != nil {
		t.Fatalf("ImportFromJellyfin() returned error: %v", err)
	}
	if len(created) != 2 {
		t.Fatalf("created = %d users, want 2", len(created))
	}

	if _, err := users.GetByJellyfinUserID(ctx, "jf-2"); !errors.Is(err, db.ErrUserNotFound) {
		t.Errorf("jf-2 was imported despite not being requested: err = %v", err)
	}

	// Importing the same ids again creates nothing further -- already-imported users are skipped.
	createdAgain, err := svc.ImportFromJellyfin(ctx, []string{"jf-1", "jf-3"}, serverCfg)
	if err != nil {
		t.Fatalf("second ImportFromJellyfin() call returned error: %v", err)
	}
	if len(createdAgain) != 0 {
		t.Errorf("re-importing already-imported users created %d more, want 0", len(createdAgain))
	}
}

// TestListUsers_ListsEveryAccount pins down #94's admin user list: every account, not just the
// caller's own.
func TestListUsers_ListsEveryAccount(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	ctx := context.Background()

	owner := createRawUser(t, users, "list-users-owner", int64(auth.PermissionAdmin))
	other := createRawUser(t, users, "list-users-other", 0)

	list, _, err := svc.ListUsers(ctx, db.ListUsersOptions{})
	if err != nil {
		t.Fatalf("ListUsers() returned error: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("ListUsers() = %d users, want 2", len(list))
	}
	ids := map[int64]bool{}
	for _, u := range list {
		ids[u.ID] = true
	}
	if !ids[owner.ID] || !ids[other.ID] {
		t.Errorf("ListUsers() = %+v, want both %d and %d", list, owner.ID, other.ID)
	}
}

// TestListUsers_FiltersByQuery pins down #166's q param: a case-insensitive substring match
// against email or username.
func TestListUsers_FiltersByQuery(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	ctx := context.Background()

	createRawUser(t, users, "alice-search-target@example.com", 0)
	createRawUser(t, users, "bob-other@example.com", 0)

	list, total, err := svc.ListUsers(ctx, db.ListUsersOptions{Query: "ALICE-SEARCH"})
	if err != nil {
		t.Fatalf("ListUsers(q) returned error: %v", err)
	}
	if total != 1 || len(list) != 1 || list[0].Email != "alice-search-target@example.com" {
		t.Fatalf("ListUsers(q=ALICE-SEARCH) = %+v (total %d), want exactly alice-search-target@example.com", list, total)
	}
}

// TestListUsers_SortsByRoleAndPaginates pins down #166's role sort (owner first, then Admin,
// then everyone else -- mirroring seerr-team/seerr's own CASE expression, not an alphabetical
// "Admin"/"Member"/"Owner" compare) and Take/Skip pagination.
func TestListUsers_SortsByRoleAndPaginates(t *testing.T) {
	users, svc := newUserManagementTestDeps(t)
	ctx := context.Background()

	owner := createRawUser(t, users, "role-sort-owner", int64(auth.PermissionAdmin)) // id 1, after TRUNCATE...RESTART IDENTITY
	member := createRawUser(t, users, "role-sort-member", 0)
	admin := createRawUser(t, users, "role-sort-admin", int64(auth.PermissionAdmin))

	ascending, total, err := svc.ListUsers(ctx, db.ListUsersOptions{SortBy: "role", Descending: false})
	if err != nil {
		t.Fatalf("ListUsers(role) returned error: %v", err)
	}
	if total != 3 || len(ascending) != 3 {
		t.Fatalf("ListUsers(role) = %d users (total %d), want 3", len(ascending), total)
	}
	if ascending[0].ID != owner.ID || ascending[1].ID != admin.ID || ascending[2].ID != member.ID {
		t.Fatalf("ListUsers(role ascending) order = %+v, want owner(%d), admin(%d), member(%d) in that order",
			ascending, owner.ID, admin.ID, member.ID)
	}

	page, total, err := svc.ListUsers(ctx, db.ListUsersOptions{SortBy: "role", Descending: false, Take: 1, Skip: 1})
	if err != nil {
		t.Fatalf("ListUsers(paginated) returned error: %v", err)
	}
	if total != 3 {
		t.Errorf("ListUsers(paginated).Total = %d, want 3 (the total ignores Take/Skip)", total)
	}
	if len(page) != 1 || page[0].ID != admin.ID {
		t.Fatalf("ListUsers(role, Take=1, Skip=1) = %+v, want just admin(%d)", page, admin.ID)
	}
}
