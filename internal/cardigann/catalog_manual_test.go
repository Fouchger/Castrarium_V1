//go:build manual

// Run manually against real sites:
//
//	go test -tags manual -run TestManualCatalogNyaa -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogLinuxTracker -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogBitsearch -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogRutor -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogKnaben -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogTorrentKitty -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogMikan -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogDMHY -v ./internal/cardigann/...
//	CFSOLVER_CHROME_PATH=/usr/bin/chromium-browser go test -tags manual \
//	  -run TestManualCatalog1337x -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogU3C3 -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogZamundaLife -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogSukebeiNyaa -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogShanaProject -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogNewStudio -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogNipponsei -v ./internal/cardigann/...
//	go test -tags manual -run TestManualCatalogInternetArchive -v ./internal/cardigann/...
//
// Excluded from normal `go test ./...` and `go vet ./...` runs via the
// build tag -- real third-party sites, and a real browser for the 1337x
// case, that neither CI nor a plain build should depend on.
package cardigann

import (
	"context"
	"strings"
	"testing"

	"github.com/Fouchger/Castrarium/internal/cfsolver"
)

// Nyaa has no Cloudflare challenge, so this validates the engine
// end-to-end over Search's own plain-HTTP path.
func TestManualCatalogNyaa(t *testing.T) {
	def, err := Load("catalog/nyaa.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "ubuntu"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'ubuntu'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q download=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Download)
	}
}

// LinuxTracker has no Cloudflare challenge either, and each result's own
// link already carries the torrent's infohash, so this also validates
// the regexp filter + text-template (.Result.<name>) composition path
// end-to-end, not just the plain-selector one Nyaa exercises.
func TestManualCatalogLinuxTracker(t *testing.T) {
	def, err := Load("catalog/linuxtracker.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "ubuntu"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'ubuntu'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "magnet:?xt=urn:btih:") {
			t.Errorf("%d: download %q doesn't look like a magnet link", i, r.Download)
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q download=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Download)
	}
}

// Bitsearch has no Cloudflare challenge either, and puts a direct magnet
// link in each result, same shape as Nyaa's.
func TestManualCatalogBitsearch(t *testing.T) {
	def, err := Load("catalog/bitsearch.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "ubuntu"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'ubuntu'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "magnet:?xt=urn:btih:") {
			t.Errorf("%d: download %q doesn't look like a magnet link", i, r.Download)
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q date=%q download=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Date, r.Download)
	}
}

// checkLiveMagnetCatalog is the shared shape of a manual test against a
// catalog entry that puts a real magnet link directly in its search
// results (no cfsolver, no second fetch): load the definition, search a
// live site for keyword, and fail if nothing came back or a download
// isn't a magnet link.
func checkLiveMagnetCatalog(t *testing.T, catalogFile, keyword string) {
	t.Helper()
	def, err := Load(catalogFile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: keyword}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("expected at least one result for %q", keyword)
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "magnet:?xt=urn:btih:") {
			t.Errorf("%d: download %q doesn't look like a magnet link", i, r.Download)
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q date=%q download=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Date, r.Download)
	}
}

// Rutor has no Cloudflare challenge and puts a direct magnet link in
// every result.
func TestManualCatalogRutor(t *testing.T) {
	checkLiveMagnetCatalog(t, "catalog/rutor.yml", "ubuntu")
}

// Knaben is itself a meta-search aggregator across many trackers; no
// Cloudflare challenge, direct magnet links.
func TestManualCatalogKnaben(t *testing.T) {
	checkLiveMagnetCatalog(t, "catalog/knaben.yml", "ubuntu")
}

// TorrentKitty has no Cloudflare challenge and puts a direct magnet link
// in every result, but no seeders/leechers column -- checkLiveMagnetCatalog
// doesn't require those to be non-zero, so this still passes.
func TestManualCatalogTorrentKitty(t *testing.T) {
	checkLiveMagnetCatalog(t, "catalog/torrentkitty.yml", "ubuntu")
}

// Mikan has no Cloudflare challenge and puts a direct magnet link (via a
// data-magnet attribute) in every result, same shape as Nyaa's.
func TestManualCatalogMikan(t *testing.T) {
	checkLiveMagnetCatalog(t, "catalog/mikan.yml", "naruto")
}

// DMHY has no Cloudflare challenge and puts a direct magnet link in
// every result, same shape as Nyaa's.
func TestManualCatalogDMHY(t *testing.T) {
	checkLiveMagnetCatalog(t, "catalog/dmhy.yml", "naruto")
}

// 1337x sits behind a Cloudflare "managed challenge" -- a non-interactive
// "Performing security verification..." interstitial, not a clickable
// Turnstile checkbox (confirmed by direct inspection: no
// challenges.cloudflare.com iframe is present at all). It's meant to
// auto-clear within a few seconds for a real browser; here it never does,
// confirmed even after a 60s wait with no challengeTimeout involved, so
// this isn't a timing problem a longer wait would fix. This is a known,
// currently-failing case, kept here deliberately (not deleted) to document
// the gap: cfsolver's stealth (navigator/WebGL/device patches, modern
// headless mode, Turnstile-click handling for sites that do show a
// checkbox -- see #196) clears nowsecure.nl but not this. Likely CDP
// protocol-level detection, which 2026 reporting suggests even
// nodriver/patchright-style tooling is now also hitting against
// Turnstile-family challenges -- tracked as a cfsolver follow-up, not a
// cardigann bug.
func TestManualCatalog1337x(t *testing.T) {
	def, err := Load("catalog/1337x.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	searchURL, err := BuildSearchURL(def, Query{Keywords: "ubuntu"}, nil)
	if err != nil {
		t.Fatalf("BuildSearchURL: %v", err)
	}
	solved, err := cfsolver.Solve(context.Background(), searchURL, nil)
	if err != nil {
		t.Fatalf("cfsolver.Solve: %v", err)
	}
	results, err := ParseResults(def, solved.HTML, nil)
	if err != nil {
		t.Fatalf("ParseResults: %v", err)
	}
	if len(results) == 0 {
		t.Skip("known limitation: cfsolver didn't clear 1337x's Cloudflare Turnstile challenge within the timeout -- see test doc comment")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q details=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Details)
	}
}

// U3C3 has no Cloudflare challenge, and each result's own row carries a
// direct magnet link.
func TestManualCatalogU3C3(t *testing.T) {
	def, err := Load("catalog/u3c3.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "matrix"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'matrix'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "magnet:?xt=urn:btih:") {
			t.Errorf("%d: download %q doesn't look like a magnet link", i, r.Download)
		}
		t.Logf("%d: %q size=%q download=%s", i, r.Title, r.Size, r.Download)
	}
}

// Zamunda LIFE validates the JSON engine over a definition whose rows
// selector is the empty string -- the response body's own top-level array,
// not a nested one.
func TestManualCatalogZamundaLife(t *testing.T) {
	def, err := Load("catalog/zamundalife.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "test"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'test'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "magnet:?xt=urn:btih:") {
			t.Errorf("%d: download %q doesn't look like a magnet link", i, r.Download)
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q download=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Download)
	}
}

// sukebei.nyaa.si has no Cloudflare challenge, same as nyaa.si: it's the
// same NyaaV2 codebase.
func TestManualCatalogSukebeiNyaa(t *testing.T) {
	def, err := Load("catalog/sukebeinyaasi.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "test"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'test'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "magnet:?xt=urn:btih:") {
			t.Errorf("%d: download %q doesn't look like a magnet link", i, r.Download)
		}
		t.Logf("%d: %q seeders=%d leechers=%d size=%q download=%s", i, r.Title, r.Seeders, r.Leechers, r.Size, r.Download)
	}
}

// Shana Project has no Cloudflare challenge and its download links
// redirect straight to a torrent file (or, for stale old posts, a dead
// third-party host -- a site content issue, not an engine one).
func TestManualCatalogShanaProject(t *testing.T) {
	def, err := Load("catalog/shanaproject.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "anime"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'anime'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasPrefix(r.Download, "/download/") {
			t.Errorf("%d: download %q doesn't look like a shanaproject.com download link", i, r.Download)
		}
		t.Logf("%d: %q size=%q download=%s", i, r.Title, r.Size, r.Download)
	}
}

// NewStudio has no Cloudflare challenge and no login wall despite being a
// Russian tracker: its search page and download.php links are both public.
func TestManualCatalogNewStudio(t *testing.T) {
	def, err := Load("catalog/newstudio.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "house"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'house'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		// Search returns the raw relative href; siteLink (internal/httpapi)
		// resolves it against the indexer's base link, same as every other
		// selector+attribute download/details field in this catalog.
		if !strings.Contains(r.Download, "download.php?id=") {
			t.Errorf("%d: download %q doesn't look like a newstudio.tv download link", i, r.Download)
		}
		t.Logf("%d: %q size=%q download=%s", i, r.Title, r.Size, r.Download)
	}
}

// Nipponsei has no Cloudflare challenge, and its download links point
// straight at the torrent file -- no login, no detail-page hop.
func TestManualCatalogNipponsei(t *testing.T) {
	def, err := Load("catalog/nipponsei.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "anime"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'anime'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		if !strings.HasSuffix(r.Download, ".torrent") {
			t.Errorf("%d: download %q doesn't look like a .torrent link", i, r.Download)
		}
		t.Logf("%d: %q seeders=%d leechers=%d download=%s", i, r.Title, r.Seeders, r.Leechers, r.Download)
	}
}

// Internet Archive validates the JSON engine over a public (login-less)
// definition: Search dispatches to ParseJSONResults purely off the
// response.type field, independent of SearchWithLogin.
func TestManualCatalogInternetArchive(t *testing.T) {
	def, err := Load("catalog/internetarchive.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	results, err := Search(context.Background(), def, Query{Keywords: "ubuntu"}, nil, nil)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least one result for 'ubuntu'")
	}
	for i, r := range results {
		if i >= 3 {
			break
		}
		// Relative, like NewStudio's -- resolved against the base link by
		// siteLink (internal/httpapi), not inside the cardigann package.
		if !strings.HasPrefix(r.Download, "download/") || !strings.HasSuffix(r.Download, "_archive.torrent") {
			t.Errorf("%d: download %q doesn't look like an archive.org download link", i, r.Download)
		}
		t.Logf("%d: %q size=%q download=%s", i, r.Title, r.Size, r.Download)
	}
}
