package httpapi

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
)

func TestParseCardigannSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"1.5 GB", int64(1.5 * (1 << 30))},
		{"500 MB", 500 * (1 << 20)},
		{"2 KB", 2 * (1 << 10)},
		{"3 TB", 3 * (1 << 40)},
		{"", 0},
		{"not a size", 0},
		{"GB", 0},
	}
	for _, c := range cases {
		if got := parseCardigannSize(c.in); got != c.want {
			t.Errorf("parseCardigannSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestReleasesFromCardigannResolvesLinks(t *testing.T) {
	def := &cardigann.Definition{Links: []string{"https://site.test/"}}
	got := releasesFromCardigann(def, []cardigann.Result{
		{Title: "a", Details: "/torrent/1", Download: "/torrent/1"},
		{Title: "b", Details: "javascript:alert(1)", Download: "magnet:?xt=urn:btih:abc"},
	})
	if got[0].DownloadURL != "https://site.test/torrent/1" || got[0].InfoURL != "https://site.test/torrent/1" {
		t.Errorf("relative link not resolved: %+v", got[0])
	}
	if got[1].InfoURL != "" || got[1].MagnetURL != got[1].DownloadURL {
		t.Errorf("unsafe link kept or magnet lost: %+v", got[1])
	}
}

func TestApplyBulkEdit(t *testing.T) {
	off := false
	ix := db.Indexer{Enabled: true, Priority: 25, Tags: []string{"a", "b"}}
	got := applyBulkEdit(ix, bulkIndexerBody{Enabled: &off, ApplyTags: "remove", Tags: []string{"a"}})
	if got.Enabled || got.Priority != 25 || len(got.Tags) != 1 || got.Tags[0] != "b" {
		t.Errorf("applyBulkEdit = %+v", got)
	}
}
