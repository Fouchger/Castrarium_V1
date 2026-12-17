//go:build integration

package integration

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newPasswordResetTestDeps(t *testing.T) (*db.UserRepository, *cache.SessionStore) {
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

	redisClient, err := cache.Connect(ctx, "localhost:6380", 0)
	if err != nil {
		t.Skipf("redis not reachable on :6380 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(func() { _ = redisClient.Close() })

	return db.NewUserRepository(pool), cache.NewSessionStore(redisClient, time.Minute)
}

// capturingEmailSender records the last email sent instead of actually sending it, so tests can
// extract the reset token without needing a real mailbox.
type capturingEmailSender struct {
	lastTo, lastSubject, lastBody string
}

func (c *capturingEmailSender) Send(_ context.Context, to, subject, body string) error {
	c.lastTo, c.lastSubject, c.lastBody = to, subject, body
	return nil
}

var resetLinkPattern = regexp.MustCompile(`resetpassword/([a-f0-9-]+)`)

func (c *capturingEmailSender) extractToken() string {
	m := resetLinkPattern.FindStringSubmatch(c.lastBody)
	if m == nil {
		return ""
	}
	return m[1]
}

func TestPasswordReset_FullFlow(t *testing.T) {
	users, sessions := newPasswordResetTestDeps(t)
	sender := &capturingEmailSender{}
	svc := auth.NewService(users, sessions, auth.WithEmailSender(sender), auth.WithAppURL("https://castrarium.example"))

	ctx := context.Background()
	email := uniqueEmail("reset-flow")
	oldHash, err := auth.HashPassword("old-password-123")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	user, err := users.CreateLocalUser(ctx, email, oldHash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	if err := svc.RequestPasswordReset(ctx, email); err != nil {
		t.Fatalf("RequestPasswordReset() returned error: %v", err)
	}
	if sender.lastTo != email {
		t.Fatalf("email sent to %q, want %q", sender.lastTo, email)
	}

	token := sender.extractToken()
	if token == "" {
		t.Fatalf("could not extract reset token from email body:\n%s", sender.lastBody)
	}

	if err := svc.CompletePasswordReset(ctx, token, "new-password-456"); err != nil {
		t.Fatalf("CompletePasswordReset() returned error: %v", err)
	}

	// Old password no longer works, new one does.
	if _, _, err := svc.Login(ctx, email, "old-password-123", "127.0.0.1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("Login() with the old password = %v, want ErrInvalidCredentials", err)
	}
	if _, _, err := svc.Login(ctx, email, "new-password-456", "127.0.0.1"); err != nil {
		t.Errorf("Login() with the new password returned error: %v", err)
	}

	// The token cannot be reused -- and this specifically tests Castrarium's deliberate fix
	// (clearing the token itself, not just its expiry).
	if err := svc.CompletePasswordReset(ctx, token, "another-password-789"); !errors.Is(err, auth.ErrInvalidOrExpiredResetToken) {
		t.Errorf("CompletePasswordReset() reusing a spent token = %v, want ErrInvalidOrExpiredResetToken", err)
	}

	_ = user
}

func TestPasswordReset_UnknownEmailStillSucceeds(t *testing.T) {
	users, sessions := newPasswordResetTestDeps(t)
	sender := &capturingEmailSender{}
	svc := auth.NewService(users, sessions, auth.WithEmailSender(sender))

	// Must not reveal whether the email exists -- same posture as login.
	if err := svc.RequestPasswordReset(context.Background(), "nobody-"+uniqueEmail("reset")); err != nil {
		t.Errorf("RequestPasswordReset() for an unknown email returned error: %v, want nil", err)
	}
	if sender.lastTo != "" {
		t.Error("an email was sent for an unknown address -- it should not have been")
	}
}

func TestPasswordReset_ExpiredTokenRejected(t *testing.T) {
	users, sessions := newPasswordResetTestDeps(t)
	svc := auth.NewService(users, sessions)
	ctx := context.Background()

	email := uniqueEmail("reset-expired")
	hash, _ := auth.HashPassword("whatever-123")
	user, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	// Set an already-expired token directly, bypassing RequestPasswordReset's 24h TTL.
	if err := users.SetPasswordResetToken(ctx, user.ID, "expired-token-fixture", time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("SetPasswordResetToken() returned error: %v", err)
	}

	if err := svc.CompletePasswordReset(ctx, "expired-token-fixture", "new-password-123"); !errors.Is(err, auth.ErrInvalidOrExpiredResetToken) {
		t.Errorf("CompletePasswordReset() with an expired token = %v, want ErrInvalidOrExpiredResetToken", err)
	}
}

func TestPasswordReset_PasswordTooShort(t *testing.T) {
	users, sessions := newPasswordResetTestDeps(t)
	svc := auth.NewService(users, sessions)
	ctx := context.Background()

	email := uniqueEmail("reset-short")
	hash, _ := auth.HashPassword("whatever-123")
	user, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	if err := users.SetPasswordResetToken(ctx, user.ID, "short-pw-token", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SetPasswordResetToken() returned error: %v", err)
	}

	if err := svc.CompletePasswordReset(ctx, "short-pw-token", "short"); !errors.Is(err, auth.ErrPasswordTooShort) {
		t.Errorf("CompletePasswordReset() with a short password = %v, want ErrPasswordTooShort", err)
	}
}
