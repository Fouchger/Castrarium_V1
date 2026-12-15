package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Default thresholds/windows for LoginRateLimiter, chosen as a sane default for issue #21 --
// not upstream's behavior (seerr-team/seerr only logs a warning on repeated failed logins, with
// no actual throttling; see internal/auth/auth.go's doc comment), so there is nothing to match.
//
// Rationale: 5 failed attempts against one account within 15 minutes is well past plausible typo
// recovery and into credential-guessing territory; locking that account out for 15 minutes makes
// guessing impractically slow without punishing a user who mistyped their password a couple of
// times. The per-IP threshold is higher (20) because one IP can legitimately represent many users
// behind NAT/a shared network -- it exists to catch a single source hammering many different
// accounts, not to replace the per-account limit.
const (
	DefaultLoginMaxAttemptsPerAccount = 5
	DefaultLoginMaxAttemptsPerIP      = 20
	DefaultLoginAttemptWindow         = 15 * time.Minute
	DefaultLoginLockoutWindow         = 15 * time.Minute
)

// LoginRateLimiter tracks failed login attempts in Redis, per account (by email) and per source
// IP, locking out whichever identity crosses its threshold first. It intentionally has no
// knowledge of whether an account actually exists -- the account-scoped counter is keyed on the
// email string a caller supplies, existing account or not, so a lockout looks identical in both
// cases and can't be used to enumerate accounts.
type LoginRateLimiter struct {
	client                *redis.Client
	maxAttemptsPerAccount int
	maxAttemptsPerIP      int
	attemptWindow         time.Duration
	lockoutWindow         time.Duration
}

// LoginRateLimiterOption configures a LoginRateLimiter at construction.
type LoginRateLimiterOption func(*LoginRateLimiter)

// WithLoginRateLimiterThresholds overrides the default per-account/per-IP attempt thresholds --
// mainly for tests that want a lockout to trip after fewer attempts.
func WithLoginRateLimiterThresholds(perAccount, perIP int) LoginRateLimiterOption {
	return func(l *LoginRateLimiter) {
		l.maxAttemptsPerAccount = perAccount
		l.maxAttemptsPerIP = perIP
	}
}

// WithLoginRateLimiterWindows overrides the default attempt/lockout windows -- mainly for tests
// that want a lockout to clear quickly rather than waiting out the real 15-minute window.
func WithLoginRateLimiterWindows(attemptWindow, lockoutWindow time.Duration) LoginRateLimiterOption {
	return func(l *LoginRateLimiter) {
		l.attemptWindow = attemptWindow
		l.lockoutWindow = lockoutWindow
	}
}

// NewLoginRateLimiter builds a LoginRateLimiter backed by client, using the Default* thresholds
// and windows unless overridden.
func NewLoginRateLimiter(client *redis.Client, opts ...LoginRateLimiterOption) *LoginRateLimiter {
	l := &LoginRateLimiter{
		client:                client,
		maxAttemptsPerAccount: DefaultLoginMaxAttemptsPerAccount,
		maxAttemptsPerIP:      DefaultLoginMaxAttemptsPerIP,
		attemptWindow:         DefaultLoginAttemptWindow,
		lockoutWindow:         DefaultLoginLockoutWindow,
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// IsLocked reports whether either the account (email) or the source IP is currently locked out.
func (l *LoginRateLimiter) IsLocked(ctx context.Context, email, ip string) (bool, error) {
	accountLocked, err := l.isLocked(ctx, "account", email)
	if err != nil {
		return false, err
	}
	if accountLocked {
		return true, nil
	}
	return l.isLocked(ctx, "ip", ip)
}

// RecordFailure records one failed attempt against both the account and the source IP, locking
// out whichever one (or both) crosses its threshold. Call this only after a login attempt has
// actually failed (wrong password, unknown account, etc.) -- never speculatively.
func (l *LoginRateLimiter) RecordFailure(ctx context.Context, email, ip string) error {
	if err := l.recordFailure(ctx, "account", email, l.maxAttemptsPerAccount); err != nil {
		return fmt.Errorf("recording account login failure: %w", err)
	}
	if err := l.recordFailure(ctx, "ip", ip, l.maxAttemptsPerIP); err != nil {
		return fmt.Errorf("recording ip login failure: %w", err)
	}
	return nil
}

// Reset clears both the account's and the source IP's failure counters and any active lockout --
// call this on a successful login, so a brief run of typos doesn't linger against the account
// after the user gets the password right.
func (l *LoginRateLimiter) Reset(ctx context.Context, email, ip string) error {
	keys := []string{
		attemptsKey("account", email), lockKey("account", email),
		attemptsKey("ip", ip), lockKey("ip", ip),
	}
	if err := l.client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("clearing login rate limit state: %w", err)
	}
	return nil
}

func (l *LoginRateLimiter) isLocked(ctx context.Context, scope, id string) (bool, error) {
	n, err := l.client.Exists(ctx, lockKey(scope, id)).Result()
	if err != nil {
		return false, fmt.Errorf("checking %s lockout: %w", scope, err)
	}
	return n > 0, nil
}

// recordFailure increments the fixed-window counter for scope/id, starting its expiry on the
// first increment, and sets a separate lockout key once count reaches max. The counter is deleted
// as soon as a lockout is set, so the account/IP starts a fresh attempt window once the lockout
// itself expires, rather than still being one failure away from re-locking immediately after.
func (l *LoginRateLimiter) recordFailure(ctx context.Context, scope, id string, max int) error {
	key := attemptsKey(scope, id)
	count, err := l.client.Incr(ctx, key).Result()
	if err != nil {
		return err
	}
	if count == 1 {
		if err := l.client.Expire(ctx, key, l.attemptWindow).Err(); err != nil {
			return err
		}
	}
	if count >= int64(max) {
		if err := l.client.Set(ctx, lockKey(scope, id), 1, l.lockoutWindow).Err(); err != nil {
			return err
		}
		if err := l.client.Del(ctx, key).Err(); err != nil {
			return err
		}
	}
	return nil
}

func attemptsKey(scope, id string) string {
	return "ratelimit:login:attempts:" + scope + ":" + id
}

func lockKey(scope, id string) string {
	return "ratelimit:login:locked:" + scope + ":" + id
}
