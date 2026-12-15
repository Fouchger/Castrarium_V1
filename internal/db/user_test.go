package db

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUser_JSONExcludesSecrets(t *testing.T) {
	hash := "bcrypt-hash"
	plexToken := "plex-secret"
	jellyfinToken := "jellyfin-secret"

	u := User{
		ID:                1,
		Email:             "user@example.com",
		PasswordHash:      &hash,
		UserType:          UserTypeLocal,
		PlexToken:         &plexToken,
		JellyfinAuthToken: &jellyfinToken,
	}

	out, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("Marshal() returned error: %v", err)
	}

	for _, secret := range []string{hash, plexToken, jellyfinToken} {
		if strings.Contains(string(out), secret) {
			t.Errorf("JSON output contains secret value %q: %s", secret, out)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	cases := map[string]string{
		"User@Example.com":   "user@example.com",
		"  user@example.com": "user@example.com",
		"ALREADY@LOWER.COM":  "already@lower.com",
	}

	for in, want := range cases {
		if got := normalizeEmail(in); got != want {
			t.Errorf("normalizeEmail(%q) = %q, want %q", in, got, want)
		}
	}
}
