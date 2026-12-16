package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
)

// ErrAdminAlreadyExists is returned by RegisterFirstAdmin once Castrarium already has at least
// one account -- this path only ever creates the very first one.
var ErrAdminAlreadyExists = errors.New("an admin account already exists")

// RegisterFirstAdmin creates Castrarium's very first account directly from an email and
// password, with ADMIN permission -- the local-auth equivalent of how LoginWithPlex and
// LoginWithJellyfin already bootstrap the first account from their own sign-in flow. Unlike a
// normal admin-created local account (CreateUser, always starts at zero permissions, reachable
// only by an existing admin), this is reachable with no session at all -- by design, since there
// is no admin yet to grant one. It only ever succeeds once: any later call, once a single account
// exists, returns ErrAdminAlreadyExists, closing the window the moment a first account exists.
//
// Deliberately NOT upstream Seerr behavior -- seerr-team/seerr's own MediaServerType enum
// (server/constants/server.ts) has no "local-only" option at all; Plex/Jellyfin/Emby sign-in is
// the only upstream bootstrap path. This is a Castrarium-specific addition, decided explicitly by
// the project owner, accepting the tradeoff that whoever reaches this endpoint first becomes
// admin -- the same tradeoff Plex/Jellyfin bootstrap already has (first successful sign-in wins),
// just reachable without owning a Plex/Jellyfin account at all.
func (s *Service) RegisterFirstAdmin(ctx context.Context, email, password string) (*db.User, string, error) {
	count, err := s.users.Count(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("counting users: %w", err)
	}
	if count != 0 {
		return nil, "", ErrAdminAlreadyExists
	}

	if len(password) < MinPasswordLength {
		return nil, "", ErrPasswordTooShort
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, "", fmt.Errorf("hashing password: %w", err)
	}

	user, err := s.users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		return nil, "", fmt.Errorf("creating admin user: %w", err)
	}

	user, err = s.users.UpdateUser(ctx, user.ID, nil, int64(PermissionAdmin))
	if err != nil {
		return nil, "", fmt.Errorf("granting admin permission: %w", err)
	}

	sessionID, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("creating session: %w", err)
	}

	return user, sessionID, nil
}

// NeedsSetup reports whether Castrarium has no accounts yet -- the frontend uses this to decide
// whether to show the first-run "create the admin account" form instead of the normal login page.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	count, err := s.users.Count(ctx)
	if err != nil {
		return false, fmt.Errorf("counting users: %w", err)
	}
	return count == 0, nil
}
