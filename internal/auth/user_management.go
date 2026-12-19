// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/routes/user/index.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only admin-managed account lifecycle is ported (create, edit, delete, bulk
// permission update, Plex/Jellyfin import) -- the request-quota, watchlist, push-subscription,
// and Tautulli-watch-data endpoints in the same upstream file belong to domains Castrarium hasn't
// built yet (media requests, #5's later issues) and are out of scope here. The owner-only
// permission-escalation rule (canMakePermissionsChange) and the owner/self-only account-
// modification rule (canModifyUser) are translated faithfully -- these are the security-critical
// part of this file and are not something to improve on casually. Castrarium has no media-request
// entity yet, so DeleteUser has nothing to cascade-delete, unlike upstream's DELETE /user/:id.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/db"
)

// OwnerUserID is id 1 -- Castrarium's first-ever account, matching the convention already used
// elsewhere in this package (LoginWithPlex/LoginWithJellyfin's bootstrap checks).
const OwnerUserID int64 = 1

var (
	// ErrUserAlreadyExists is returned by CreateUser for a duplicate email.
	ErrUserAlreadyExists = errors.New("user already exists with submitted email")
	// ErrCannotModifyUser covers both of upstream's two "you may not touch this account" cases:
	// the target already holds ADMIN and the requester is neither the owner nor that same
	// account, or the requester is trying to change their own permission level (never allowed,
	// for anyone, including the owner -- see UpdateUser).
	ErrCannotModifyUser = errors.New("you do not have permission to modify this user")
	// ErrCannotGrantAdmin is returned when a non-owner requester's edit would grant or keep the
	// ADMIN permission on any account -- only the owner may do that.
	ErrCannotGrantAdmin = errors.New("you do not have permission to grant this level of access")
	// ErrOwnerCannotBeDeleted is returned for any attempt to delete the owner account (id 1).
	ErrOwnerCannotBeDeleted = errors.New("this account cannot be deleted")
	// ErrCannotDeleteAdmin is returned when a non-owner requester tries to delete an account that
	// holds ADMIN.
	ErrCannotDeleteAdmin = errors.New("you cannot delete users with administrative privileges")
)

// canMakePermissionsChange reports whether requesterID may apply newPermissions to some account
// -- ported from canMakePermissionsChange: only the owner (id 1) may grant or modify the ADMIN
// permission, on any account, including their own.
func canMakePermissionsChange(newPermissions int64, requesterID int64) bool {
	return !(HasAny(newPermissions) && requesterID != OwnerUserID)
}

// canModifyUser reports whether requesterID may modify target at all (edit or delete) -- ported
// from canModifyUser: once an account holds ADMIN, only the owner or that account itself may
// touch it; a non-owner admin cannot modify a *different* admin account.
func canModifyUser(target *db.User, requesterID int64) bool {
	return !HasAny(target.Permissions) || requesterID == OwnerUserID || requesterID == target.ID
}

// defaultPermissions returns the instance's configured default permission bitmask for new
// admin-created/imported accounts (#125), or 0 if none is configured (WithGeneralSettings never
// called) or the lookup itself fails -- callers already treat 0 as "no permissions", the same
// fallback this always used before the setting existed, so a settings-lookup error degrades to
// that familiar behavior rather than failing account creation outright.
func (s *Service) defaultPermissions(ctx context.Context) int64 {
	if s.generalSettings == nil {
		return 0
	}
	settings, err := s.generalSettings.GetGeneralSettings(ctx)
	if err != nil {
		return 0
	}
	return settings.DefaultPermissions
}

// resolveAppURL returns GeneralSettings.ApplicationURL (#143) if it's set, otherwise falls back
// to s.appURL (CASTRARIUM_APP_URL) -- so an admin can override the deploy-time env var from the
// General settings tab without a restart, while an unconfigured instance still works exactly as
// before the setting existed.
func (s *Service) resolveAppURL(ctx context.Context) string {
	if s.generalSettings != nil {
		if settings, err := s.generalSettings.GetGeneralSettings(ctx); err == nil && settings.ApplicationURL != "" {
			return settings.ApplicationURL
		}
	}
	return s.appURL
}

// CreateUser creates a new local-auth account (#29). Starts with the instance's configured
// default permissions (#125, 0 if none configured -- see defaultPermissions), not a caller-
// supplied value: this method still never accepts one directly, so there is no per-request
// privilege-escalation path through account creation. Setting a non-zero default (including
// ADMIN) is itself gated behind PermissionManageSettings, the same posture as any other settings
// change -- an explicit instance-wide administrative default, not a backdoor. If password is
// empty, a random one is generated and emailed to email via s.emailSender; the returned
// generatedPassword is non-empty only in that case. Authorization (who may call this at all) is
// the HTTP layer's job -- see internal/api's RequirePermission(..., PermissionManageUsers), not
// this method's.
func (s *Service) CreateUser(ctx context.Context, email, username, password string) (user *db.User, generatedPassword string, err error) {
	if _, err := s.users.GetByEmail(ctx, email); err == nil {
		return nil, "", ErrUserAlreadyExists
	} else if !errors.Is(err, db.ErrUserNotFound) {
		return nil, "", fmt.Errorf("checking for existing user: %w", err)
	}

	plainPassword := password
	if plainPassword == "" {
		plainPassword, err = generateRandomPassword()
		if err != nil {
			return nil, "", fmt.Errorf("generating password: %w", err)
		}
		generatedPassword = plainPassword
	}

	hash, err := HashPassword(plainPassword)
	if err != nil {
		return nil, "", err
	}

	user, err = s.users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		return nil, "", fmt.Errorf("creating user: %w", err)
	}

	defaultPerms := s.defaultPermissions(ctx)
	if username != "" || defaultPerms != 0 {
		// A brand-new user has no username yet (CreateLocalUser never sets one), so passing nil
		// here when username == "" clears a field that's already NULL -- safe only because
		// this runs immediately after creation, not a general-purpose "leave username alone"
		// update (UpdateUser always sets username to exactly what's passed, never "unchanged").
		var unamePtr *string
		if username != "" {
			unamePtr = &username
		}
		user, err = s.users.UpdateUser(ctx, user.ID, unamePtr, defaultPerms)
		if err != nil {
			return nil, "", fmt.Errorf("setting username/default permissions: %w", err)
		}
	}

	if generatedPassword != "" {
		subject := "Your Castrarium account"
		body := newAccountEmailBody(s.resolveAppURL(ctx), email, generatedPassword)
		if err := s.emailSender.Send(ctx, email, subject, body); err != nil {
			return nil, "", fmt.Errorf("emailing generated password: %w", err)
		}
	}

	return user, generatedPassword, nil
}

// UpdateUser edits targetID's username and/or permissions (#29) -- either pointer nil means
// "leave unchanged". Ported rules from upstream's PUT /user/:id, kept together in one method
// because they interact: only the owner may modify the owner's own record; once an account holds
// ADMIN, only the owner or that account itself may modify it; no one -- including the owner --
// may change their *own* permission level through this call; and only the owner may grant or
// keep ADMIN on any account. Returns db.ErrUserNotFound unwrapped if targetID doesn't exist, so
// callers can map it to 404.
func (s *Service) UpdateUser(ctx context.Context, requesterID, targetID int64, username *string, permissions *int64) (*db.User, error) {
	target, err := s.users.GetByID(ctx, targetID)
	if errors.Is(err, db.ErrUserNotFound) {
		return nil, db.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("looking up user: %w", err)
	}

	if target.ID == OwnerUserID && requesterID != OwnerUserID {
		return nil, ErrCannotModifyUser
	}

	selfPermissionChange := permissions != nil && requesterID == targetID && *permissions != target.Permissions
	if !canModifyUser(target, requesterID) || selfPermissionChange {
		return nil, ErrCannotModifyUser
	}

	if permissions != nil && !canMakePermissionsChange(*permissions, requesterID) {
		return nil, ErrCannotGrantAdmin
	}

	newUsername := target.Username
	if username != nil {
		newUsername = username
	}
	newPermissions := target.Permissions
	if permissions != nil {
		newPermissions = *permissions
	}

	updated, err := s.users.UpdateUser(ctx, targetID, newUsername, newPermissions)
	if err != nil {
		return nil, fmt.Errorf("updating user: %w", err)
	}
	return updated, nil
}

// UpdateUsersPermissions bulk-applies permissions to every id in ids (#29) -- ported from
// upstream's PUT /user. The owner may target any account; a non-owner is silently restricted to
// ids other than the owner's (id 1), matching upstream's own filtering rather than erroring on
// it. Within the remaining set, an id that fails canModifyUser, or is the requester's own id
// (self-permission-changes are never allowed -- see UpdateUser), is silently skipped rather than
// failing the whole batch, again matching upstream. Returns the users that were actually updated.
func (s *Service) UpdateUsersPermissions(ctx context.Context, requesterID int64, ids []int64, permissions int64) ([]*db.User, error) {
	if !canMakePermissionsChange(permissions, requesterID) {
		return nil, ErrCannotGrantAdmin
	}

	isOwner := requesterID == OwnerUserID
	var filteredIDs []int64
	for _, id := range ids {
		if isOwner || id != OwnerUserID {
			filteredIDs = append(filteredIDs, id)
		}
	}

	targets, err := s.users.GetByIDs(ctx, filteredIDs)
	if err != nil {
		return nil, fmt.Errorf("looking up users: %w", err)
	}

	var updated []*db.User
	for _, target := range targets {
		if target.ID == requesterID || !canModifyUser(target, requesterID) {
			continue
		}
		saved, err := s.users.UpdateUser(ctx, target.ID, target.Username, permissions)
		if err != nil {
			return nil, fmt.Errorf("updating user %d: %w", target.ID, err)
		}
		updated = append(updated, saved)
	}
	return updated, nil
}

// DeleteUser deletes targetID (#29). Ported rules from upstream's DELETE /user/:id: the owner
// account (id 1) can never be deleted, and no one but the owner may delete an account that holds
// ADMIN. Returns db.ErrUserNotFound unwrapped if targetID doesn't exist.
func (s *Service) DeleteUser(ctx context.Context, requesterID, targetID int64) (*db.User, error) {
	target, err := s.users.GetByID(ctx, targetID)
	if errors.Is(err, db.ErrUserNotFound) {
		return nil, db.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("looking up user: %w", err)
	}

	if target.ID == OwnerUserID {
		return nil, ErrOwnerCannotBeDeleted
	}
	if HasAny(target.Permissions) && requesterID != OwnerUserID {
		return nil, ErrCannotDeleteAdmin
	}

	if err := s.users.DeleteUser(ctx, targetID); err != nil {
		return nil, fmt.Errorf("deleting user: %w", err)
	}
	return target, nil
}

// ListUsers lists accounts matching opts (#94's admin user list, #166's filter/sort/pagination).
// Authorization (PermissionManageUsers) is the HTTP layer's job, same posture as CreateUser.
func (s *Service) ListUsers(ctx context.Context, opts db.ListUsersOptions) ([]*db.User, int, error) {
	return s.users.ListUsers(ctx, opts)
}

// GetUserByID looks up a single account by id -- for an admin-only endpoint that needs another
// user's own record (e.g. that user's Plex watchlist, #122), not just the full list. Returns
// db.ErrUserNotFound if none matches. Authorization is the HTTP layer's job, same posture as
// ListUsers.
func (s *Service) GetUserByID(ctx context.Context, id int64) (*db.User, error) {
	return s.users.GetByID(ctx, id)
}

// ImportFromPlex creates (or links) local Castrarium accounts from the Plex server's own
// shared-user list, using the owner account's stored Plex token -- no separate per-user
// authentication is needed. Ported from upstream's POST /user/import-from-plex. If plexIDs is
// non-nil, only those Plex account ids are considered for *creation* (an account already linked,
// found by Plex id or email, is still linked/promoted regardless) -- nil means "every account
// with server access." machineID identifies the admin's own Plex server
// (PlexLoginConfig.MachineID). Unlike upstream, this never refreshes an avatar or display name --
// Castrarium's User has neither field (yet).
func (s *Service) ImportFromPlex(ctx context.Context, plexIDs []string, machineID string) (created []*db.User, linked int, err error) {
	owner, err := s.users.GetByID(ctx, OwnerUserID)
	if err != nil {
		return nil, 0, fmt.Errorf("looking up owner account: %w", err)
	}
	ownerToken := ""
	if owner.PlexToken != nil {
		ownerToken = *owner.PlexToken
	}

	client := s.newPlexClient(ownerToken)
	plexUsers, err := client.GetUsersWithServerAccess(ctx, machineID)
	if err != nil {
		return nil, 0, fmt.Errorf("listing plex server users: %w", err)
	}

	// Computed once, not per user (#125) -- every account created in this one import batch gets
	// the same default, not whatever the setting happened to be when each individual row ran.
	defaultPerms := s.defaultPermissions(ctx)

	for _, pu := range plexUsers {
		if pu.Email == "" {
			continue
		}
		plexIDStr := strconv.Itoa(pu.ID)

		existing, lookupErr := s.users.GetByPlexID(ctx, plexIDStr)
		if errors.Is(lookupErr, db.ErrUserNotFound) {
			existing, lookupErr = s.users.GetByEmail(ctx, pu.Email)
		}
		if lookupErr != nil && !errors.Is(lookupErr, db.ErrUserNotFound) {
			return nil, 0, fmt.Errorf("looking up existing user for plex id %s: %w", plexIDStr, lookupErr)
		}

		if lookupErr == nil {
			if existing.UserType == db.UserTypeLocal {
				if err := s.users.PromoteLocalUserToPlex(ctx, existing.ID, plexIDStr); err != nil {
					return nil, 0, fmt.Errorf("promoting local user %d to plex: %w", existing.ID, err)
				}
			}
			linked++
			continue
		}

		if !wantsPlexID(plexIDs, plexIDStr) {
			continue
		}

		newUser, err := s.users.CreatePlexUser(ctx, pu.Email, plexIDStr, "", pu.Thumb, defaultPerms)
		if err != nil {
			return nil, 0, fmt.Errorf("creating plex user %s: %w", plexIDStr, err)
		}
		created = append(created, newUser)
	}

	return created, linked, nil
}

func wantsPlexID(ids []string, id string) bool {
	if ids == nil {
		return true
	}
	for _, want := range ids {
		if want == id {
			return true
		}
	}
	return false
}

// ImportFromJellyfin creates local Castrarium accounts from the configured Jellyfin/Emby server's
// own user list, for every id in jellyfinUserIDs that isn't already imported -- using the owner
// account's stored device id/API token, no separate per-user authentication needed. Ported from
// upstream's POST /user/import-from-jellyfin. Jellyfin accounts have no email of their own
// (unlike Plex); the imported Name is stored as Email, matching upstream's own behavior (a
// Jellyfin-sourced "email" is really just the Jellyfin username), not a Castrarium-specific
// choice.
func (s *Service) ImportFromJellyfin(ctx context.Context, jellyfinUserIDs []string, serverCfg JellyfinServerConfig) ([]*db.User, error) {
	owner, err := s.users.GetByID(ctx, OwnerUserID)
	if err != nil {
		return nil, fmt.Errorf("looking up owner account: %w", err)
	}
	ownerDeviceID := ""
	if owner.JellyfinDeviceID != nil {
		ownerDeviceID = *owner.JellyfinDeviceID
	}
	ownerToken := ""
	if owner.JellyfinAuthToken != nil {
		ownerToken = *owner.JellyfinAuthToken
	}

	client := NewJellyfinClient(serverCfg.baseURL(), ownerToken, ownerDeviceID, serverCfg.IsEmby)
	jellyfinUsers, err := client.GetUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing jellyfin users: %w", err)
	}

	byID := make(map[string]JellyfinServerUser, len(jellyfinUsers))
	for _, u := range jellyfinUsers {
		byID[u.ID] = u
	}

	// Computed once, not per user (#125) -- same reasoning as ImportFromPlex's own comment.
	defaultPerms := s.defaultPermissions(ctx)

	var created []*db.User
	for _, wantID := range jellyfinUserIDs {
		ju, ok := byID[wantID]
		if !ok {
			continue
		}

		if _, err := s.users.GetByJellyfinUserID(ctx, wantID); err == nil {
			continue // already imported
		} else if !errors.Is(err, db.ErrUserNotFound) {
			return nil, fmt.Errorf("checking for existing jellyfin user %s: %w", wantID, err)
		}

		deviceID := jellyfinDeviceIDFor(ju.Name)
		newUser, err := s.users.CreateJellyfinUser(ctx, ju.Name, wantID, deviceID, "", jellyfinAvatarURL(serverCfg, wantID), nil, defaultPerms)
		if err != nil {
			return nil, fmt.Errorf("creating jellyfin user %s: %w", wantID, err)
		}
		created = append(created, newUser)
	}

	return created, nil
}

// generateRandomPassword returns a cryptographically random password for CreateUser's
// no-explicit-password path -- 18 random bytes, base64url-encoded (144 bits of entropy, well
// past any plausible brute-force budget).
func generateRandomPassword() (string, error) {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func newAccountEmailBody(appURL, email, password string) string {
	destination := "your Castrarium server"
	if appURL != "" {
		destination = appURL
	}
	return "An account has been created for you on Castrarium.\n\n" +
		"Email: " + email + "\n" +
		"Temporary password: " + password + "\n\n" +
		"Sign in at " + destination + " and change your password as soon as possible."
}
