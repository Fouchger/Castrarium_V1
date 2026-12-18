//go:build integration

package integration

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

func newPasswordResetTestDeps(t *testing.T) (*db.UserRepository, *cache.SessionStore, *db.GeneralSettingsRepository) {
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

	return db.NewUserRepository(pool), cache.NewSessionStore(redisClient, time.Minute), db.NewGeneralSettingsRepository(pool)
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
	users, sessions, _ := newPasswordResetTestDeps(t)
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
	users, sessions, _ := newPasswordResetTestDeps(t)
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
	users, sessions, _ := newPasswordResetTestDeps(t)
	svc := auth.NewService(users, sessions)
	ctx := context.Background()

	email := uniqueEmail("reset-expired")
	hash, _ := auth.HashPassword("whatever-123")
	user, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	// Set an already-expired token directly, bypassing RequestPasswordReset's 24h TTL.
	token := uniqueToken("expired-token-fixture")
	if err := users.SetPasswordResetToken(ctx, user.ID, token, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("SetPasswordResetToken() returned error: %v", err)
	}

	if err := svc.CompletePasswordReset(ctx, token, "new-password-123"); !errors.Is(err, auth.ErrInvalidOrExpiredResetToken) {
		t.Errorf("CompletePasswordReset() with an expired token = %v, want ErrInvalidOrExpiredResetToken", err)
	}
}

func TestPasswordReset_PasswordTooShort(t *testing.T) {
	users, sessions, _ := newPasswordResetTestDeps(t)
	svc := auth.NewService(users, sessions)
	ctx := context.Background()

	email := uniqueEmail("reset-short")
	hash, _ := auth.HashPassword("whatever-123")
	user, err := users.CreateLocalUser(ctx, email, hash)
	if err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}
	token := uniqueToken("short-pw-token")
	if err := users.SetPasswordResetToken(ctx, user.ID, token, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("SetPasswordResetToken() returned error: %v", err)
	}

	if err := svc.CompletePasswordReset(ctx, token, "short"); !errors.Is(err, auth.ErrPasswordTooShort) {
		t.Errorf("CompletePasswordReset() with a short password = %v, want ErrPasswordTooShort", err)
	}
}

func TestPasswordReset_DBApplicationURLOverridesEnvVarDefault(t *testing.T) {
	// #143: GeneralSettings.ApplicationURL, when set, takes priority over WithAppURL's
	// deploy-time (env var) default -- an admin can override it from the General settings tab
	// without a restart.
	users, sessions, settingsRepo := newPasswordResetTestDeps(t)
	ctx := context.Background()

	settings, err := settingsRepo.GetGeneralSettings(ctx)
	if err != nil {
		t.Fatalf("GetGeneralSettings() returned error: %v", err)
	}
	settings.ApplicationURL = "https://from-the-db.example"
	if _, err := settingsRepo.UpdateGeneralSettings(ctx, *settings); err != nil {
		t.Fatalf("UpdateGeneralSettings() returned error: %v", err)
	}
	// general_settings is a shared singleton row across this whole test binary run -- restore it
	// so a later test doesn't inherit this ApplicationURL.
	t.Cleanup(func() {
		reset := *settings
		reset.ApplicationURL = ""
		_, _ = settingsRepo.UpdateGeneralSettings(context.Background(), reset)
	})

	sender := &capturingEmailSender{}
	svc := auth.NewService(users, sessions,
		auth.WithEmailSender(sender),
		auth.WithAppURL("https://from-the-env-var.example"),
		auth.WithGeneralSettings(settingsRepo),
	)

	email := uniqueEmail("reset-db-url")
	hash, err := auth.HashPassword("old-password-123")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	if err := svc.RequestPasswordReset(ctx, email); err != nil {
		t.Fatalf("RequestPasswordReset() returned error: %v", err)
	}
	if !strings.Contains(sender.lastBody, "https://from-the-db.example") {
		t.Errorf("email body = %q, want it to contain the DB-backed ApplicationURL, not the env-var default", sender.lastBody)
	}
	if strings.Contains(sender.lastBody, "from-the-env-var") {
		t.Errorf("email body = %q, should not contain the env-var default once a DB value is set", sender.lastBody)
	}
}
