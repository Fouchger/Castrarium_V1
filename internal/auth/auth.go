// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr),
// file server/routes/auth.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: local email/password login (#17) and Plex SSO login (#26, see plex.go) are
// ported here; Jellyfin/Emby SSO + Quick Connect (#27) and password reset (#28) are tracked as
// their own issues, not silently dropped. Session issuance uses Castrarium's own Redis-backed
// internal/cache.SessionStore (see #16) instead of upstream's cookie-session middleware. Local
// account *creation* is out of scope for this package (see #29, Admin milestone) -- see this
// package's doc comment on Service.Login for what that implies about how a first local account
// exists; Plex/Jellyfin SSO have their own bootstrap path (see LoginWithPlex) that doesn't need one.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"golang.org/x/crypto/bcrypt"

	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// BcryptCost is the minimum cost AGENTS.md/issue #17 require for password hashing.
const BcryptCost = 12

// ErrInvalidCredentials is returned for a login with an unknown email, a wrong password, or an
// account that isn't a local-auth account at all (e.g. Plex/Jellyfin-only, once those exist).
// Deliberately the same error in every case -- callers must not tell an attacker which one it was.
var ErrInvalidCredentials = errors.New("invalid email or password")

// Service is Castrarium's login/session logic (local, and now Plex SSO). It does not create
// *local* accounts -- that's a separate concern (admin user management, #29, Admin milestone),
// not yet built. Until it is, test fixtures and any manual setup create local users directly via
// db.UserRepository.CreateLocalUser, using HashPassword for the password. Plex accounts, in
// contrast, bootstrap themselves -- see LoginWithPlex.
type Service struct {
	users    *db.UserRepository
	sessions *cache.SessionStore
	// plexBaseURL overrides DefaultPlexBaseURL when set -- empty in production, set by
	// WithPlexBaseURL in tests that fake Plex.tv with an httptest.Server.
	plexBaseURL string
	// emailSender sends password-reset emails (#28). Defaults to a no-op if never set via
	// WithEmailSender -- see password_reset.go for what that implies.
	emailSender notifications.EmailSender
	// appURL, if set, is used to build a clickable password-reset link; otherwise the email
	// contains the raw token instead of a link (still functional, just less convenient).
	appURL string
}

// Option configures a Service at construction. See WithPlexBaseURL, WithEmailSender, WithAppURL.
type Option func(*Service)

// WithPlexBaseURL overrides the Plex.tv base URL a Service's Plex clients use -- for tests only;
// production code should never call this.
func WithPlexBaseURL(url string) Option {
	return func(s *Service) { s.plexBaseURL = url }
}

// WithEmailSender sets the sender password-reset emails go through.
func WithEmailSender(sender notifications.EmailSender) Option {
	return func(s *Service) { s.emailSender = sender }
}

// WithAppURL sets the base URL used to build password-reset links.
func WithAppURL(url string) Option {
	return func(s *Service) { s.appURL = url }
}

// NewService builds an auth Service. Without WithEmailSender, password-reset emails are logged
// rather than sent -- functional for local development, not for production.
func NewService(users *db.UserRepository, sessions *cache.SessionStore, opts ...Option) *Service {
	s := &Service{users: users, sessions: sessions}
	for _, opt := range opts {
		opt(s)
	}
	if s.emailSender == nil {
		s.emailSender = notifications.NewLogEmailSender(slog.Default())
	}
	return s
}

func (s *Service) newPlexClient(token string) *PlexClient {
	if s.plexBaseURL != "" {
		return NewPlexClientWithBaseURL(s.plexBaseURL, token)
	}
	return NewPlexClient(token)
}

// HashPassword bcrypt-hashes password at BcryptCost, for use by whatever eventually creates local
// accounts (not this package).
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return string(hash), nil
}

// Login verifies email+password against a local-auth user and starts a session. Returns
// ErrInvalidCredentials for any failure reason (unknown email, wrong password, non-local
// account) -- never anything more specific.
func (s *Service) Login(ctx context.Context, email, password string) (*db.User, string, error) {
	user, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, db.ErrUserNotFound) {
		return nil, "", ErrInvalidCredentials
	}
	if err != nil {
		return nil, "", fmt.Errorf("looking up user: %w", err)
	}

	if user.UserType != db.UserTypeLocal || user.PasswordHash == nil {
		return nil, "", ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		return nil, "", ErrInvalidCredentials
	}

	sessionID, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("creating session: %w", err)
	}

	return user, sessionID, nil
}

// Logout ends sessionID. Ending an already-expired or unknown session is a no-op, not an error.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.sessions.Delete(ctx, sessionID)
}

// Authenticate resolves sessionID to the User it belongs to. Returns ErrInvalidCredentials if the
// session doesn't exist/has expired, or db.ErrUserNotFound in the (abnormal) case the session
// outlived its user.
func (s *Service) Authenticate(ctx context.Context, sessionID string) (*db.User, error) {
	data, err := s.sessions.Get(ctx, sessionID)
	if errors.Is(err, cache.ErrSessionNotFound) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("reading session: %w", err)
	}

	user, err := s.users.GetByID(ctx, data.UserID)
	if err != nil {
		return nil, err
	}

	return user, nil
}
