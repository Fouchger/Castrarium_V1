package cache

import "testing"

func TestSessionKey(t *testing.T) {
	if got, want := sessionKey("abc"), "session:abc"; got != want {
		t.Errorf("sessionKey(%q) = %q, want %q", "abc", got, want)
	}
}
