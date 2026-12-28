package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
)

func TestTorrentStillActiveByHash(t *testing.T) {
	torrents := []qbittorrent.Torrent{
		{Hash: "abc123", Name: "Some.Other.Release"},
	}
	if !torrentStillActive(torrents, "abc123", "Some.Release.Title") {
		t.Error("expected a hash match to report the torrent as still active")
	}
}

func TestTorrentStillActiveByName(t *testing.T) {
	torrents := []qbittorrent.Torrent{
		{Hash: "", Name: "Some.Release.Title"},
	}
	if !torrentStillActive(torrents, "", "Some.Release.Title") {
		t.Error("expected a name match (empty hash) to report the torrent as still active")
	}
}

func TestTorrentStillActiveNoMatch(t *testing.T) {
	torrents := []qbittorrent.Torrent{
		{Hash: "zzz999", Name: "Unrelated.Release"},
	}
	if torrentStillActive(torrents, "abc123", "Some.Release.Title") {
		t.Error("expected no match to report the torrent as not active")
	}
}

func TestTorrentStillActiveEmptyQueue(t *testing.T) {
	if torrentStillActive(nil, "abc123", "Some.Release.Title") {
		t.Error("expected an empty queue to report not active")
	}
}

// fakeQbittorrent records whether it was sent a URL (the plain
// AddTorrent-by-URL path) or a file (AddTorrentFile), for
// sendReleaseToQbittorrentForIndexer's fallback tests below.
func fakeQbittorrent(t *testing.T) (*httptest.Server, *bool, *bool) {
	t.Helper()
	gotURL := false
	gotFile := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); strings.HasPrefix(ct, "multipart/form-data") {
			gotFile = true
		} else {
			_ = r.ParseForm()
			if r.FormValue("urls") != "" {
				gotURL = true
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	return server, &gotURL, &gotFile
}

func TestSendReleaseToQbittorrentForIndexerNonCardigannFallsBackToURL(t *testing.T) {
	server, gotURL, gotFile := fakeQbittorrent(t)
	defer server.Close()
	client := qbittorrent.NewClient(server.URL)

	ix := db.Indexer{Implementation: models.IndexerImplementationTorznab}
	if err := sendReleaseToQbittorrentForIndexer(context.Background(), nil, client, ix, "https://example.invalid/some.torrent", "radarr-download"); err != nil {
		t.Fatalf("sendReleaseToQbittorrentForIndexer: %v", err)
	}
	if !*gotURL || *gotFile {
		t.Errorf("expected AddTorrent-by-URL, got gotURL=%v gotFile=%v", *gotURL, *gotFile)
	}
}

func TestSendReleaseToQbittorrentForIndexerUnknownCatalogFallsBackToURL(t *testing.T) {
	server, gotURL, gotFile := fakeQbittorrent(t)
	defer server.Close()
	client := qbittorrent.NewClient(server.URL)

	settings, _ := json.Marshal(cardigannSettings{CatalogID: "not-a-real-catalog-id"})
	ix := db.Indexer{Implementation: models.IndexerImplementationCardigann, Settings: settings}
	if err := sendReleaseToQbittorrentForIndexer(context.Background(), nil, client, ix, "https://example.invalid/some.torrent", "radarr-download"); err != nil {
		t.Fatalf("sendReleaseToQbittorrentForIndexer: %v", err)
	}
	if !*gotURL || *gotFile {
		t.Errorf("expected AddTorrent-by-URL, got gotURL=%v gotFile=%v", *gotURL, *gotFile)
	}
}

func TestSendReleaseToQbittorrentForIndexerLoginlessCardigannFallsBackToURL(t *testing.T) {
	server, gotURL, gotFile := fakeQbittorrent(t)
	defer server.Close()
	client := qbittorrent.NewClient(server.URL)

	// 1337x has no login block, so this should behave exactly like a
	// plain Torznab indexer: hand qbittorrent the URL to fetch itself.
	settings, _ := json.Marshal(cardigannSettings{CatalogID: "1337x"})
	ix := db.Indexer{Implementation: models.IndexerImplementationCardigann, Settings: settings}
	if err := sendReleaseToQbittorrentForIndexer(context.Background(), nil, client, ix, "https://1337x.to/torrent/123/x/", "radarr-download"); err != nil {
		t.Fatalf("sendReleaseToQbittorrentForIndexer: %v", err)
	}
	if !*gotURL || *gotFile {
		t.Errorf("expected AddTorrent-by-URL, got gotURL=%v gotFile=%v", *gotURL, *gotFile)
	}
}

// torrentdownload (public, no login) has a two-step download: (#433) --
// its DownloadURL at grab time is really the row's own details-page
// link, standing in for a direct one the search page never carries.
// sendReleaseToQbittorrentForIndexer must fetch that details page itself
// and run it through torrentdownload's own download.selectors before
// handing qbittorrent anything.
func TestSendReleaseToQbittorrentForIndexerTwoStepDownloadResolvesMagnet(t *testing.T) {
	detailsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html><body><a href="magnet:?xt=urn:btih:DEADBEEF">magnet</a></body></html>`))
	}))
	defer detailsServer.Close()

	qbtServer, gotURL, gotFile := fakeQbittorrent(t)
	defer qbtServer.Close()
	client := qbittorrent.NewClient(qbtServer.URL)

	settings, _ := json.Marshal(cardigannSettings{CatalogID: "torrentdownload"})
	ix := db.Indexer{Implementation: models.IndexerImplementationCardigann, Settings: settings}
	if err := sendReleaseToQbittorrentForIndexer(context.Background(), nil, client, ix, detailsServer.URL+"/t/123", "radarr-download"); err != nil {
		t.Fatalf("sendReleaseToQbittorrentForIndexer: %v", err)
	}
	if !*gotURL || *gotFile {
		t.Errorf("expected AddTorrent-by-URL with the resolved magnet, got gotURL=%v gotFile=%v", *gotURL, *gotFile)
	}
}

func TestFilenameFromURL(t *testing.T) {
	cases := map[string]string{
		"https://www.torrentleech.org/download/123/some.movie.torrent": "some.movie.torrent",
		"https://example.invalid/":                                     "release.torrent",
		"not a url at all \x7f":                                        "release.torrent",
	}
	for in, want := range cases {
		if got := filenameFromURL(in); got != want {
			t.Errorf("filenameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGluetunHealthy(t *testing.T) {
	cases := []struct {
		name   string
		status dockerctl.Status
		want   bool
	}{
		{"running and healthy", dockerctl.Status{Exists: true, Running: true, Health: "healthy"}, true},
		{"running but starting", dockerctl.Status{Exists: true, Running: true, Health: "starting"}, false},
		{"running but unhealthy", dockerctl.Status{Exists: true, Running: true, Health: "unhealthy"}, false},
		{"running with no healthcheck recorded", dockerctl.Status{Exists: true, Running: true, Health: ""}, false},
		{"not running", dockerctl.Status{Exists: true, Running: false, Health: "healthy"}, false},
		{"container not created", dockerctl.Status{Exists: false}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := gluetunHealthy(c.status); got != c.want {
				t.Errorf("gluetunHealthy(%+v) = %v, want %v", c.status, got, c.want)
			}
		})
	}
}
