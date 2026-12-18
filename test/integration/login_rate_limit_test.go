//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/cache"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
)

// newRateLimitedAuthTestDeps is like newAuthTestDeps but wires a LoginRateLimiter with short,
// test-friendly thresholds/windows -- real production values (5 attempts, 15-minute windows)
// would make "confirm it clears after the window" an impractically slow test.
func newRateLimitedAuthTestDeps(t *testing.T, maxAttemptsPerAccount, maxAttemptsPerIP int, attemptWindow, lockoutWindow time.Duration) (*db.UserRepository, *auth.Service) {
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

	users := db.NewUserRepository(pool)
	sessions := cache.NewSessionStore(redisClient, time.Minute)
	limiter := cache.NewLoginRateLimiter(redisClient,
		cache.WithLoginRateLimiterThresholds(maxAttemptsPerAccount, maxAttemptsPerIP),
		cache.WithLoginRateLimiterWindows(attemptWindow, lockoutWindow),
	)
	return users, auth.NewService(users, sessions, auth.WithLoginRateLimiter(limiter))
}

func TestLogin_LockoutAfterTooManyFailedAttempts_ThenClearsAfterWindow(t *testing.T) {
	const maxAttemptsPerAccount = 3
	users, svc := newRateLimitedAuthTestDeps(t, maxAttemptsPerAccount, 1000, time.Minute, 300*time.Millisecond)
	ctx := context.Background()

	email := uniqueEmail("rate-limit")
	ip := uniqueIP("lockout")
	hash, err := auth.HashPassword("correct-password")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	// maxAttemptsPerAccount wrong-password attempts: each still reports ErrInvalidCredentials
	// (the lockout only takes effect on the *next* attempt after the threshold is reached).
	for i := 1; i <= maxAttemptsPerAccount; i++ {
		if _, _, err := svc.Login(ctx, email, "wrong-password", ip); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("Login() attempt %d = %v, want ErrInvalidCredentials", i, err)
		}
	}

	// The account is now locked -- even the *correct* password is rejected, with a distinct
	// error from "wrong credentials" so the HTTP layer can return 429 rather than 401.
	if _, _, err := svc.Login(ctx, email, "correct-password", ip); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("Login() while locked out = %v, want ErrTooManyAttempts", err)
	}

	// After the (short, test-only) lockout window elapses, the correct password succeeds again.
	time.Sleep(400 * time.Millisecond)
	user, sessionID, err := svc.Login(ctx, email, "correct-password", ip)
	if err != nil {
		t.Fatalf("Login() after lockout window elapsed returned error: %v", err)
	}
	if user.Email != email || sessionID == "" {
		t.Errorf("Login() after lockout window elapsed = %+v / %q, want a valid user/session", user, sessionID)
	}
}

func TestLogin_LockoutDoesNotRevealAccountExistence(t *testing.T) {
	const maxAttemptsPerAccount = 3
	_, svc := newRateLimitedAuthTestDeps(t, maxAttemptsPerAccount, 1000, time.Minute, time.Minute)
	ctx := context.Background()

	unknownEmail := uniqueEmail("never-registered")
	ip := uniqueIP("unknown-account")

	// An account that was never created locks out identically to a real one -- the rate
	// limiter keys purely on the email string supplied, never on a DB lookup, so there is
	// nothing here for an attacker to distinguish.
	for i := 1; i <= maxAttemptsPerAccount; i++ {
		if _, _, err := svc.Login(ctx, unknownEmail, "whatever", ip); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("Login() attempt %d for an unknown email = %v, want ErrInvalidCredentials", i, err)
		}
	}

	if _, _, err := svc.Login(ctx, unknownEmail, "whatever", ip); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("Login() for an unknown, now-locked email = %v, want ErrTooManyAttempts (same as a real account)", err)
	}
}

func TestLogin_SuccessfulLoginResetsFailureCount(t *testing.T) {
	const maxAttemptsPerAccount = 3
	users, svc := newRateLimitedAuthTestDeps(t, maxAttemptsPerAccount, 1000, time.Minute, time.Minute)
	ctx := context.Background()

	email := uniqueEmail("reset-on-success")
	ip := uniqueIP("reset")
	hash, err := auth.HashPassword("correct-password")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, email, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	// One fewer than the threshold, then a successful login -- this must NOT leave the account
	// one failure away from locking on the next mistake, since the success should have reset
	// the counter back to zero.
	for i := 1; i < maxAttemptsPerAccount; i++ {
		if _, _, err := svc.Login(ctx, email, "wrong-password", ip); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("Login() attempt %d = %v, want ErrInvalidCredentials", i, err)
		}
	}
	if _, _, err := svc.Login(ctx, email, "correct-password", ip); err != nil {
		t.Fatalf("Login() with the correct password returned error: %v", err)
	}

	for i := 1; i < maxAttemptsPerAccount; i++ {
		if _, _, err := svc.Login(ctx, email, "wrong-password", ip); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("post-reset Login() attempt %d = %v, want ErrInvalidCredentials (not yet locked)", i, err)
		}
	}
	if _, _, err := svc.Login(ctx, email, "correct-password", ip); err != nil {
		t.Fatalf("Login() with the correct password after a second near-miss run returned error: %v, want success (reset must have taken effect)", err)
	}
}

func TestLogin_IPLockoutBlocksEvenWithCorrectPasswordOnADifferentAccount(t *testing.T) {
	const maxAttemptsPerIP = 3
	users, svc := newRateLimitedAuthTestDeps(t, 1000, maxAttemptsPerIP, time.Minute, time.Minute)
	ctx := context.Background()

	ip := uniqueIP("shared-source")

	// Fail against maxAttemptsPerIP different, nonexistent accounts from the same source IP --
	// this should trip the per-IP lockout even though no single account came close to its own
	// (much higher) per-account threshold.
	for i := 0; i < maxAttemptsPerIP; i++ {
		email := uniqueEmail("ip-scan")
		if _, _, err := svc.Login(ctx, email, "whatever", ip); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("Login() attempt %d (account %d/%d) = %v, want ErrInvalidCredentials", i, i, maxAttemptsPerIP, err)
		}
	}

	// A real account, correct password, same source IP -- still blocked, by IP, not account.
	realEmail := uniqueEmail("real-account-behind-locked-ip")
	hash, err := auth.HashPassword("correct-password")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if _, err := users.CreateLocalUser(ctx, realEmail, hash); err != nil {
		t.Fatalf("CreateLocalUser() returned error: %v", err)
	}

	if _, _, err := svc.Login(ctx, realEmail, "correct-password", ip); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("Login() for a valid, unlocked account behind a locked-out IP = %v, want ErrTooManyAttempts", err)
	}

	// The same account from a *different* IP is unaffected -- the lockout is scoped to the
	// identity that actually tripped it.
	if _, _, err := svc.Login(ctx, realEmail, "correct-password", uniqueIP("different-source")); err != nil {
		t.Fatalf("Login() for the same account from a different IP returned error: %v, want success", err)
	}
}
