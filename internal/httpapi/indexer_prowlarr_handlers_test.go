package httpapi

import (
	"net/url"
	"testing"

	"github.com/Fouchger/Castrarium/internal/indexers"
)

// feedSearchParams (#350) is what makes handleIndexerFeed's own per-mode
// query parameters (season/ep/imdbid/tvdbid, and the t= mode) reach
// SearchIndexer at all -- before this, nothing in Castrarium's own
// Torznab-facing API parsed them.
func TestFeedSearchParamsReadsEveryField(t *testing.T) {
	q, err := url.ParseQuery("t=tvsearch&q=a+show&season=3&ep=7&imdbid=tt0133093&tvdbid=12345&cat=5000")
	if err != nil {
		t.Fatalf("ParseQuery: %v", err)
	}
	got := feedSearchParams(q)
	want := indexers.SearchParams{Mode: "tvsearch", Season: "3", Ep: "7", IMDBID: "tt0133093", TVDBID: "12345"}
	if got != want {
		t.Errorf("feedSearchParams = %+v, want %+v", got, want)
	}
}

// A plain keyword search (no t=, no season/ep/imdbid/tvdbid) is the zero
// value -- SearchIndexer and its downstream callers treat that exactly as
// they did before #350 added SearchParams at all.
func TestFeedSearchParamsZeroValueForPlainSearch(t *testing.T) {
	q, err := url.ParseQuery("q=ubuntu&cat=5000")
	if err != nil {
		t.Fatalf("ParseQuery: %v", err)
	}
	got := feedSearchParams(q)
	if got != (indexers.SearchParams{}) {
		t.Errorf("feedSearchParams = %+v, want the zero value", got)
	}
}
