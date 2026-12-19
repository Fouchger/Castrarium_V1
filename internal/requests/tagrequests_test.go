package requests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Fouchger/Castrarium/internal/mediaservers"
)

func TestSanitizeDisplayName(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"José García", "Jose-Garcia"},
		{"  weird@@@ name!! ", "weird-name"},
		{"Already-Fine_123", "Already-Fine123"},
		{"---leading and trailing---", "leading-and-trailing"},
		{"Ünïcödé Tëst", "Unicode-Test"},
	}
	for _, c := range cases {
		if got := sanitizeDisplayName(c.name); got != c.want {
			t.Errorf("sanitizeDisplayName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFindRequesterTagID(t *testing.T) {
	if !findRequesterTagID(42, "42-jane") {
		t.Error("findRequesterTagID: new-style hyphen label not matched")
	}
	if !findRequesterTagID(42, "42 - jane") {
		t.Error("findRequesterTagID: old-style spaced label not matched")
	}
	if findRequesterTagID(42, "420-someone-else") {
		t.Error("findRequesterTagID: must not match a different user id that happens to share a numeric prefix")
	}
	if findRequesterTagID(42, "4k") {
		t.Error("findRequesterTagID: must not match an unrelated tag")
	}
}

func TestResolveOrCreateRadarrTag_FindsExisting(t *testing.T) {
	var createCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/tag":
			_, _ = w.Write([]byte(`[{"id":9,"label":"42-jane"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/tag":
			createCalled = true
			_, _ = w.Write([]byte(`{"id":99,"label":"should-not-be-used"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := mediaservers.NewRadarrClient(srv.URL, "test-key")
	id, err := resolveOrCreateRadarrTag(context.Background(), client, 42, "Jane Doe")
	if err != nil {
		t.Fatalf("resolveOrCreateRadarrTag() returned error: %v", err)
	}
	if id != 9 {
		t.Errorf("resolveOrCreateRadarrTag() = %d, want 9 (the existing tag)", id)
	}
	if createCalled {
		t.Error("resolveOrCreateRadarrTag() created a new tag when a matching one already existed")
	}
}

func TestResolveOrCreateRadarrTag_CreatesWhenMissing(t *testing.T) {
	var gotLabel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/tag":
			_, _ = w.Write([]byte(`[{"id":1,"label":"unrelated"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v3/tag":
			var body struct {
				Label string `json:"label"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotLabel = body.Label
			_, _ = w.Write([]byte(`{"id":55,"label":"` + body.Label + `"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := mediaservers.NewRadarrClient(srv.URL, "test-key")
	id, err := resolveOrCreateRadarrTag(context.Background(), client, 42, "Jane Doe")
	if err != nil {
		t.Fatalf("resolveOrCreateRadarrTag() returned error: %v", err)
	}
	if id != 55 {
		t.Errorf("resolveOrCreateRadarrTag() = %d, want 55 (the newly created tag)", id)
	}
	if gotLabel != "42-Jane-Doe" {
		t.Errorf("created tag label = %q, want %q", gotLabel, "42-Jane-Doe")
	}
}
