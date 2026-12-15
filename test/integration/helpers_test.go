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
