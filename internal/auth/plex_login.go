// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/routes/auth.ts (the POST /auth/plex handler), commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: upstream treats user id=1 as an implicit "main"/admin user record for the
// access-check base; Castrarium does the same (GetByID(ctx, 1)) rather than adding a separate
// "is main user" column, since nothing else yet needs that distinction. Upstream's
// account.email === mainUser.email case-insensitive compare is replicated via normalizeEmail.
package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
)

// ErrPlexAccessDenied is returned when a Plex account doesn't match the admin's identity and
// doesn't have sharing access to the admin's configured Plex server (or an unmatched account
// exists but auto-creation is disabled).
var ErrPlexAccessDenied = errors.New("plex account does not have access to this server")

// PlexLoginConfig is the subset of config.Config LoginWithPlex needs -- passed explicitly rather
// than importing internal/config here, to keep this package independent of it.
type PlexLoginConfig struct {
	// MachineID identifies the admin's own Plex server; empty means Plex SSO isn't configured.
	MachineID string
	// AutoCreateAccounts gates auto-creating an account for an unmatched-but-access-granted
	// account -- upstream's newPlexLogin toggle, reused here for the same purpose.
	AutoCreateAccounts bool
	// DefaultPermissions is granted to an account auto-created this way.
	DefaultPermissions int64
}

// LoginWithPlex exchanges a Plex auth token for a Castrarium session. The first-ever login
// (empty users table) bootstraps that account as admin -- the Plex-SSO equivalent of how local
// auth has no registration endpoint of its own (see Service's doc comment). After bootstrap,
// access is granted only to the admin's own Plex identity, or an account Plex.tv confirms has
// sharing access to the admin's configured server.
func (s *Service) LoginWithPlex(ctx context.Context, plexAuthToken string, cfg PlexLoginConfig) (*db.User, string, error) {
	client := s.newPlexClient(plexAuthToken)
	account, err := client.GetUser(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("verifying plex token: %w", err)
	}
	plexID := strconv.Itoa(account.ID)

	user, err := s.findExistingPlexUser(ctx, plexID, account.Email)
	if err != nil {
		return nil, "", err
	}

	if user != nil {
		if err := s.users.UpdatePlexToken(ctx, user.ID, plexID, account.AuthToken, account.Thumb); err != nil {
			return nil, "", fmt.Errorf("updating plex token: %w", err)
		}
	} else {
		user, err = s.bootstrapOrCreatePlexUser(ctx, account, plexID, cfg)
		if err != nil {
			return nil, "", err
		}
	}

	sessionID, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("creating session: %w", err)
	}

	return user, sessionID, nil
}

func (s *Service) findExistingPlexUser(ctx context.Context, plexID, email string) (*db.User, error) {
	user, err := s.users.GetByPlexID(ctx, plexID)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, db.ErrUserNotFound) {
		return nil, fmt.Errorf("looking up user by plex id: %w", err)
	}

	user, err = s.users.GetByEmail(ctx, email)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, db.ErrUserNotFound) {
		return nil, fmt.Errorf("looking up user by email: %w", err)
	}

	return nil, nil
}

func (s *Service) bootstrapOrCreatePlexUser(ctx context.Context, account *PlexUser, plexID string, cfg PlexLoginConfig) (*db.User, error) {
	count, err := s.users.Count(ctx)
	if err != nil {
		return nil, fmt.Errorf("counting users: %w", err)
	}

	if count == 0 {
		user, err := s.users.CreatePlexUser(ctx, account.Email, plexID, account.AuthToken, account.Thumb, int64(PermissionAdmin))
		if err != nil {
			return nil, fmt.Errorf("creating admin user: %w", err)
		}
		return user, nil
	}

	granted, err := s.checkPlexServerAccess(ctx, account, plexID, cfg.MachineID)
	if err != nil {
		return nil, err
	}
	if !granted || !cfg.AutoCreateAccounts {
		return nil, ErrPlexAccessDenied
	}

	user, err := s.users.CreatePlexUser(ctx, account.Email, plexID, account.AuthToken, account.Thumb, cfg.DefaultPermissions)
	if err != nil {
		return nil, fmt.Errorf("creating user: %w", err)
	}
	return user, nil
}

// checkPlexServerAccess decides whether account should be let in, given the admin (user id 1):
// same Plex identity, same email with the admin not yet linked to any Plex account, or Plex.tv
// itself confirming sharing access to the admin's server.
func (s *Service) checkPlexServerAccess(ctx context.Context, account *PlexUser, plexID string, machineID string) (bool, error) {
	mainUser, err := s.users.GetByID(ctx, 1)
	if errors.Is(err, db.ErrUserNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("looking up admin user: %w", err)
	}

	if mainUser.PlexID != nil && *mainUser.PlexID == plexID {
		return true, nil
	}
	if mainUser.PlexID == nil && mainUser.Email == strings.ToLower(strings.TrimSpace(account.Email)) {
		return true, nil
	}
	if mainUser.PlexToken == nil {
		return false, nil
	}

	adminClient := s.newPlexClient(*mainUser.PlexToken)
	return adminClient.CheckUserAccess(ctx, account.ID, machineID), nil
}
