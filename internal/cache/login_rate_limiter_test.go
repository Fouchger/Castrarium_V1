package cache

import (
	"testing"
	"time"
)

func TestAttemptsKey(t *testing.T) {
	if got, want := attemptsKey("account", "a@b.com"), "ratelimit:login:attempts:account:a@b.com"; got != want {
		t.Errorf("attemptsKey() = %q, want %q", got, want)
	}
	if got, want := attemptsKey("ip", "1.2.3.4"), "ratelimit:login:attempts:ip:1.2.3.4"; got != want {
		t.Errorf("attemptsKey() = %q, want %q", got, want)
	}
}

func TestLockKey(t *testing.T) {
	if got, want := lockKey("account", "a@b.com"), "ratelimit:login:locked:account:a@b.com"; got != want {
		t.Errorf("lockKey() = %q, want %q", got, want)
	}
	if got, want := lockKey("ip", "1.2.3.4"), "ratelimit:login:locked:ip:1.2.3.4"; got != want {
		t.Errorf("lockKey() = %q, want %q", got, want)
	}
}

func TestNewLoginRateLimiter_Defaults(t *testing.T) {
	l := NewLoginRateLimiter(nil)
	if l.maxAttemptsPerAccount != DefaultLoginMaxAttemptsPerAccount {
		t.Errorf("maxAttemptsPerAccount = %d, want %d", l.maxAttemptsPerAccount, DefaultLoginMaxAttemptsPerAccount)
	}
	if l.maxAttemptsPerIP != DefaultLoginMaxAttemptsPerIP {
		t.Errorf("maxAttemptsPerIP = %d, want %d", l.maxAttemptsPerIP, DefaultLoginMaxAttemptsPerIP)
	}
	if l.attemptWindow != DefaultLoginAttemptWindow {
		t.Errorf("attemptWindow = %v, want %v", l.attemptWindow, DefaultLoginAttemptWindow)
	}
	if l.lockoutWindow != DefaultLoginLockoutWindow {
		t.Errorf("lockoutWindow = %v, want %v", l.lockoutWindow, DefaultLoginLockoutWindow)
	}
}

func TestNewLoginRateLimiter_Overrides(t *testing.T) {
	l := NewLoginRateLimiter(nil,
		WithLoginRateLimiterThresholds(3, 10),
		WithLoginRateLimiterWindows(time.Millisecond, 2*time.Millisecond),
	)
	if l.maxAttemptsPerAccount != 3 || l.maxAttemptsPerIP != 10 {
		t.Errorf("thresholds = %d/%d, want 3/10", l.maxAttemptsPerAccount, l.maxAttemptsPerIP)
	}
	if l.attemptWindow != time.Millisecond || l.lockoutWindow != 2*time.Millisecond {
		t.Errorf("windows = %v/%v, want 1ms/2ms", l.attemptWindow, l.lockoutWindow)
	}
}
