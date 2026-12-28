package cardigann

import (
	"crypto/sha1" //nolint:gosec // matching the fingerprint algorithm under test
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestApplyCertPinsAcceptsListedFingerprint(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sum := sha1.Sum(srv.Certificate().Raw) //nolint:gosec
	fingerprint := hex.EncodeToString(sum[:])

	def := &Definition{ID: "test", Certificates: []string{fingerprint}}
	client := &http.Client{}
	applyCertPins(client, def)

	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("Get with pinned cert: %v", err)
	}
	resp.Body.Close()
}

func TestApplyCertPinsRejectsUnlistedFingerprint(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	def := &Definition{ID: "test", Certificates: []string{"0000000000000000000000000000000000000000"}}
	client := &http.Client{}
	applyCertPins(client, def)

	if _, err := client.Get(srv.URL); err == nil {
		t.Fatal("expected an unpinned self-signed certificate to still fail verification")
	}
}

func TestApplyCertPinsNoOpWithoutCertificates(t *testing.T) {
	def := &Definition{ID: "test"}
	client := &http.Client{}
	applyCertPins(client, def)
	if client.Transport != nil {
		t.Fatal("applyCertPins should leave client.Transport untouched when Certificates is empty")
	}
}

func TestNormalizeFingerprint(t *testing.T) {
	for in, want := range map[string]string{
		"8C:42:EA:BB": "8c42eabb",
		"8c42eabb":    "8c42eabb",
		"8C42EABB":    "8c42eabb",
	} {
		if got := normalizeFingerprint(in); got != want {
			t.Errorf("normalizeFingerprint(%q) = %q, want %q", in, got, want)
		}
	}
}
