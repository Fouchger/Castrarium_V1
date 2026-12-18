//go:build integration

package integration

import (
	"fmt"
	"time"
)

// uniqueEmail returns an email address unique to this test run, so re-running these tests
// against the same (persistent) dev database volume never collides with a previous run's rows --
// these tests don't truncate the users table, by design, since other tests may run concurrently.
func uniqueEmail(local string) string {
	return fmt.Sprintf("%s+%d@example.com", local, time.Now().UnixNano())
}

// uniqueIP returns a source-IP-shaped string unique to this test run, so login-rate-limiting
// tests (#21) sharing the same Redis instance never collide with each other's per-IP counters.
// It never needs to be a real, routable address -- it's used only as a Redis key.
func uniqueIP(label string) string {
	return fmt.Sprintf("198.51.100.%d-%s", time.Now().UnixNano(), label)
}

// uniqueToken returns a token string unique to this test run, so a fixture-style literal (e.g. a
// password-reset token) re-running against the same persistent dev database never collides with
// a previous run's row on a unique constraint.
func uniqueToken(label string) string {
	return fmt.Sprintf("%s-%d", label, time.Now().UnixNano())
}
