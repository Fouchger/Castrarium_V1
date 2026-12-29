package httpapi

import (
	"strings"
	"testing"
)

// A forwarded address counts only from a trusted proxy.
func TestForwardedClient(t *testing.T) {
	trusted, err := parseNetworks("172.18.0.0/16, 10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, peer string
		forwarded  []string
		want       string
	}{
		{"trusted proxy", "172.18.0.5", []string{"203.0.113.7"}, "203.0.113.7"},
		{"chain of proxies", "10.0.0.1", []string{"198.51.100.2, 203.0.113.7, 172.18.0.5"}, "203.0.113.7"},
		{"forged by an untrusted peer", "203.0.113.9", []string{"10.0.0.1"}, ""},
		{"not an address", "10.0.0.1", []string{"unknown"}, ""},
	} {
		if got := forwardedClient(c.peer, c.forwarded, trusted); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if _, err := parseNetworks("10.0.0.0/8, everyone"); err == nil {
		t.Error("an entry that is not a network was accepted")
	}
}

// Whatever email is submitted, the key kept for it has one size.
func TestAccountKeyIsBounded(t *testing.T) {
	if a, b := accountKey("10.0.0.1", "A@example.test"), accountKey("10.0.0.1", "a@example.test"); a != b {
		t.Error("the case of an address made a new account")
	}
	if got := len(accountKey("10.0.0.1", strings.Repeat("a", 100_000))); got > 64 {
		t.Errorf("key is %d bytes", got)
	}
}
