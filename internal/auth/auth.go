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

// ErrTooManyAttempts is returned when a login is blocked by rate limiting (#21) -- either the
// account or the source IP has too many recent failed attempts. Returned identically whether or
// not the account exists (the rate limiter keys on the email string supplied, not on a DB
// lookup), so, like ErrInvalidCredentials, it cannot be used to enumerate accounts.
var ErrTooManyAttempts = errors.New("too many login attempts, try again later")

// Service is Castrarium's login/session logic (local, Plex SSO, Jellyfin SSO) and, since #29,
// admin-managed account lifecycle (create/edit/delete/import -- see user_management.go). Plex
// and Jellyfin SSO accounts bootstrap/auto-create themselves on first login instead -- see
// LoginWithPlex/LoginWithJellyfin -- #29's CreateUser is specifically for local accounts an
// admin provisions ahead of time.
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
	// resolveAppURL (#143) prefers GeneralSettings.ApplicationURL over this when both are set --
	// this remains the deploy-time (env var) fallback.
	appURL string
	// loginLimiter, if set, rate-limits local Login attempts (#21). Nil (the zero value, and
	// what every test that doesn't care about rate limiting gets by not passing the option)
	// disables rate limiting entirely rather than requiring every caller to wire one up.
	loginLimiter *cache.LoginRateLimiter
	// generalSettings, if set, backs defaultPermissions (#125) -- nil (the zero value) means
	// every test that doesn't care about default-permission configuration gets the previous,
	// always-zero behavior exactly, without having to wire one up.
	generalSettings *db.GeneralSettingsRepository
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

// WithLoginRateLimiter enables login rate-limiting/lockout (#21) using limiter. Without this
// option, Login never rate-limits -- production wiring (internal/app) should always pass one;
// most tests intentionally don't, so a login failure in a test can't accidentally trip a lockout
// that then fails an unrelated later test sharing the same Redis instance.
func WithLoginRateLimiter(limiter *cache.LoginRateLimiter) Option {
	return func(s *Service) { s.loginLimiter = limiter }
}

// WithGeneralSettings wires the configured default-permissions setting (#125's Users settings
// tab) into admin-created/imported account creation. Without this option, CreateUser/
// ImportFromPlex/ImportFromJellyfin all behave exactly as before this existed (zero permissions).
func WithGeneralSettings(settings *db.GeneralSettingsRepository) Option {
	return func(s *Service) { s.generalSettings = settings }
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
// account) -- never anything more specific -- or ErrTooManyAttempts if rate limiting (#21) has
// locked out this account or source IP. ip is the caller's source IP, used only for rate
// limiting; pass "" if the caller has no meaningful one (e.g. an internal call) -- rate limiting
// then applies only the per-account threshold, never the per-IP one, for that call.
func (s *Service) Login(ctx context.Context, email, password, ip string) (*db.User, string, error) {
	if s.loginLimiter != nil {
		locked, err := s.loginLimiter.IsLocked(ctx, email, ip)
		if err != nil {
			return nil, "", fmt.Errorf("checking login rate limit: %w", err)
		}
		if locked {
			return nil, "", ErrTooManyAttempts
		}
	}

	user, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, db.ErrUserNotFound) {
		return nil, "", s.failLogin(ctx, email, ip)
	}
	if err != nil {
		return nil, "", fmt.Errorf("looking up user: %w", err)
	}

	if user.UserType != db.UserTypeLocal || user.PasswordHash == nil {
		return nil, "", s.failLogin(ctx, email, ip)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		return nil, "", s.failLogin(ctx, email, ip)
	}

	if s.loginLimiter != nil {
		if err := s.loginLimiter.Reset(ctx, email, ip); err != nil {
			return nil, "", fmt.Errorf("resetting login rate limit: %w", err)
		}
	}

	sessionID, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("creating session: %w", err)
	}

	return user, sessionID, nil
}

// failLogin records a failed attempt against the rate limiter, if one is configured, and returns
// the standard ErrInvalidCredentials -- a single place for every "this login attempt failed" exit
// point in Login to do that bookkeeping identically.
func (s *Service) failLogin(ctx context.Context, email, ip string) error {
	if s.loginLimiter != nil {
		if err := s.loginLimiter.RecordFailure(ctx, email, ip); err != nil {
			return fmt.Errorf("recording login failure: %w", err)
		}
	}
	return ErrInvalidCredentials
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
