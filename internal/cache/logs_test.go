package cache

import "testing"

func TestLogsKey(t *testing.T) {
	if got, want := logsKey(), "logs:recent"; got != want {
		t.Errorf("logsKey() = %q, want %q", got, want)
	}
}
