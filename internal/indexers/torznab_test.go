package indexers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// SearchWithParams (#350) is Search's counterpart for a caller that has
// per-mode query parameters to forward -- Castrarium itself proxying an
// external Torznab client's own tvsearch/movie/... request. These tests
// cover the forwarding itself; TestSearchMovie (movie_test.go) already
// covers Search/SearchMovie's existing zero-params behavior, unaffected by
// SearchParams' addition.
func TestSearchWithParamsForwardsEveryField(t *testing.T) {
	var gotQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer server.Close()

	_, err := SearchWithParams(context.Background(), Target{BaseURL: server.URL, APIPath: "/api"}, "ubuntu", []int{5000},
		SearchParams{Mode: "tvsearch", Season: "3", Ep: "7", IMDBID: "tt0133093", TVDBID: "12345"})
	if err != nil {
		t.Fatalf("SearchWithParams: %v", err)
	}
	for name, want := range map[string]string{
		"t": "tvsearch", "q": "ubuntu", "cat": "5000",
		"season": "3", "ep": "7", "imdbid": "0133093", "tvdbid": "12345",
	} {
		if got := gotQuery.Get(name); got != want {
			t.Errorf("query param %s = %q, want %q (full query: %q)", name, got, want, gotQuery.Encode())
		}
	}
}

// Mode "" defaults to "search", same as Search's own hardcoded mode did
// before SearchParams existed.
func TestSearchWithParamsEmptyModeDefaultsToSearch(t *testing.T) {
	var gotMode string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMode = r.URL.Query().Get("t")
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer server.Close()

	if _, err := SearchWithParams(context.Background(), Target{BaseURL: server.URL, APIPath: "/api"}, "x", nil, SearchParams{}); err != nil {
		t.Fatalf("SearchWithParams: %v", err)
	}
	if gotMode != "search" {
		t.Errorf("t = %q, want search", gotMode)
	}
}

// A caller with no season/ep/imdbid/tvdbid to forward (Search's own case)
// sends none of those query parameters at all, not empty ones.
func TestSearchWithParamsOmitsUnsetFields(t *testing.T) {
	var gotQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`<rss><channel></channel></rss>`))
	}))
	defer server.Close()

	if _, err := SearchWithParams(context.Background(), Target{BaseURL: server.URL, APIPath: "/api"}, "x", nil, SearchParams{}); err != nil {
		t.Fatalf("SearchWithParams: %v", err)
	}
	for _, name := range []string{"season", "ep", "imdbid", "tvdbid"} {
		if _, ok := gotQuery[name]; ok {
			t.Errorf("query param %s set to %q, want absent", name, gotQuery.Get(name))
		}
	}
}
