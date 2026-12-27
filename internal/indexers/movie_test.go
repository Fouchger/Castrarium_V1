package indexers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/Fouchger/Castrarium/internal/indexerproxy"
)

func TestSearchMovie(t *testing.T) {
	const feed = `<?xml version="1.0"?><rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel><item>
<title>A.Movie.1999.1080p.BluRay-GRP</title><guid>g1</guid><link>http://x/dl</link>
<torznab:attr name="imdbid" value="tt0133093"/><torznab:attr name="infohash" value="ABCDEF"/>
<torznab:attr name="downloadvolumefactor" value="0"/></item></channel></rss>`
	for _, byID := range []bool{true, false} {
		var searched []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if q.Get("t") == "caps" {
				params := "q"
				if byID {
					params = "q,imdbid"
				}
				_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/>` +
					`<movie-search available="yes" supportedParams="` + params + `"/></searching></caps>`))
				return
			}
			searched = append(searched, q.Get("t")+" "+q.Get("imdbid")+q.Get("q"))
			_, _ = w.Write([]byte(feed))
		}))
		releases, err := SearchMovie(context.Background(), Target{BaseURL: server.URL, APIPath: "/api"},
			MovieQuery{Title: "A Movie", Year: 1999, ImdbID: "tt0133093"})
		server.Close()
		if err != nil || len(releases) != 1 {
			t.Fatalf("byID=%v: %v, %d releases", byID, err, len(releases))
		}
		want := "search A Movie 1999"
		if byID {
			want = "movie 0133093"
		}
		if len(searched) != 1 || searched[0] != want {
			t.Errorf("byID=%v: searched %q, want %q", byID, searched, want)
		}
		got := releases[0]
		if got.InfoHash == "" || got.ImdbID == "" || got.IndexerFlags == 0 {
			t.Errorf("attributes not read: %+v", got)
		}
	}
}

// Both the capability check and the search of an id search go through the
// indexer's proxy.
func TestSearchMovieThroughProxy(t *testing.T) {
	var seen []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Host+" "+r.URL.Query().Get("t"))
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><movie-search available="yes" supportedParams="imdbid"/></searching></caps>`))
			return
		}
		_, _ = w.Write([]byte(`<rss><channel><item><title>A.Movie.1999</title></item></channel></rss>`))
	}))
	defer proxy.Close()
	address, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	_, err = SearchMovie(context.Background(), Target{
		BaseURL: "http://indexer.invalid", APIPath: "/api",
		Proxy: &indexerproxy.Config{Type: indexerproxy.TypeHTTP, Host: address.Hostname(), Port: port},
	}, MovieQuery{Title: "A Movie", ImdbID: "tt0133093"})
	want := []string{"indexer.invalid caps", "indexer.invalid movie"}
	if err != nil || !slices.Equal(seen, want) {
		t.Errorf("err = %v, proxied %q, want %q", err, seen, want)
	}
}
