// Package indexers implements a generic Torznab/Newznab client: the
// standard protocol upstream Prowlarr itself uses for the large majority of
// indexers (anything that isn't a bespoke HTML-scraping "Cardigann"
// definition). Supporting it generically, rather than one client per
// tracker, is how this module can work with any Torznab-compatible indexer
// — including an upstream Prowlarr or Jackett instance used as an
// aggregator — without needing a per-site implementation.
package indexers

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/indexerproxy"
)

// Target describes enough of an indexer row to query it; kept separate from
// db.Indexer so this package has no dependency on the db package. Proxy
// (#211/#349), when non-nil, routes this request through it -- for a
// Torznab indexer that sits behind the same kind of Cloudflare IP-
// reputation block a Cardigann one can (see internal/cardigann's own
// use of indexerproxy).
type Target struct {
	BaseURL    string
	APIPath    string
	APIKey     string
	Categories []int
	Proxy      *indexerproxy.Config
}

const requestTimeout = 20 * time.Second

// client returns a request client routed through t.Proxy, or the shared
// default direct client when t.Proxy is nil.
func (t Target) client() (*http.Client, error) {
	if t.Proxy == nil {
		return httpClient, nil
	}
	transport, err := t.Proxy.Transport()
	if err != nil {
		return nil, err
	}
	return &http.Client{Timeout: requestTimeout, Transport: transport}, nil
}

type capsResponse struct {
	XMLName xml.Name `xml:"caps"`
	Server  struct {
		Title string `xml:"title,attr"`
	} `xml:"server"`
}

type rssResponse struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title    string `xml:"title"`
	Link     string `xml:"link"`
	GUID     string `xml:"guid"`
	Comments string `xml:"comments"`
	PubDate  string `xml:"pubDate"`
	Size     int64  `xml:"size"`
	Attrs    []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"attr"`
}

// Release is one search result, trimmed to what the Search UI and the feed
// show. The pointer fields are nil when the indexer doesn't report them.
type Release struct {
	Title       string    `json:"title"`
	DownloadURL string    `json:"downloadUrl"`
	Size        int64     `json:"size"`
	PublishDate time.Time `json:"publishDate"`
	GUID        string    `json:"guid,omitempty"`
	InfoURL     string    `json:"infoUrl,omitempty"`
	MagnetURL   string    `json:"magnetUrl,omitempty"`
	Seeders     *int      `json:"seeders,omitempty"`
	Leechers    *int      `json:"leechers,omitempty"`
	Grabs       *int      `json:"grabs,omitempty"`
	Files       *int      `json:"files,omitempty"`
	Categories  []int     `json:"categories,omitempty"`
	// ImdbID ("tt…"), TmdbID and InfoHash are "" or 0 when not reported.
	ImdbID   string `json:"imdbId,omitempty"`
	TmdbID   int    `json:"tmdbId,omitempty"`
	InfoHash string `json:"infoHash,omitempty"`
	// IndexerFlags are the bits of models.IndexerFlags.
	IndexerFlags int `json:"indexerFlags,omitempty"`
}

func (t Target) endpoint() (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(t.BaseURL, "/") + "/" + strings.TrimLeft(t.APIPath, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid indexer URL: %w", err)
	}
	return u, nil
}

var httpClient = &http.Client{Timeout: requestTimeout}

// TestCaps calls the indexer's `t=caps` endpoint to confirm it's reachable
// and speaks Torznab/Newznab, mirroring Prowlarr's "Test" button.
func TestCaps(ctx context.Context, t Target) error {
	u, err := t.endpoint()
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("t", "caps")
	if t.APIKey != "" {
		q.Set("apikey", t.APIKey)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	client, err := t.client()
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("indexer unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("indexer returned HTTP %d", resp.StatusCode)
	}
	var caps capsResponse
	if err := xml.NewDecoder(resp.Body).Decode(&caps); err != nil {
		return fmt.Errorf("unexpected response from indexer: %w", err)
	}
	return nil
}

// Search issues a `t=search` query against the indexer and returns its
// parsed results, mirroring Prowlarr's manual Search page.
func Search(ctx context.Context, t Target, query string, categories []int) ([]Release, error) {
	return SearchWithParams(ctx, t, query, categories, SearchParams{})
}

// SearchParams carries the per-mode query parameters a Torznab/Newznab
// search can take beyond free-text keywords and categories (#350) -- the
// parameters a Sonarr/Radarr-style external client queries a Torznab feed
// with: Mode picks the search type ("tvsearch", "movie", ...; "" and
// "search" are equivalent, a plain keyword search), and Season/Ep/IMDBID/
// TVDBID narrow it further. All are "" when the caller didn't supply one.
type SearchParams struct {
	Mode   string
	Season string
	Ep     string
	IMDBID string
	TVDBID string
}

// SearchWithParams is Search's counterpart for a caller that has per-mode
// parameters to forward (#350) -- used when Castrarium itself is proxying
// an external Torznab client's own tvsearch/movie/... request (see
// httpapi.SearchIndexer) rather than running its own plain keyword search.
// Search(ctx, t, query, categories) is just this with a zero SearchParams,
// so every existing caller is unaffected.
func SearchWithParams(ctx context.Context, t Target, query string, categories []int, p SearchParams) ([]Release, error) {
	mode := p.Mode
	if mode == "" {
		mode = "search"
	}
	params := map[string]string{}
	if query != "" {
		params["q"] = query
	}
	if p.Season != "" {
		params["season"] = p.Season
	}
	if p.Ep != "" {
		params["ep"] = p.Ep
	}
	if id := strings.TrimPrefix(p.IMDBID, "tt"); id != "" {
		params["imdbid"] = id
	}
	if p.TVDBID != "" {
		params["tvdbid"] = p.TVDBID
	}
	return search(ctx, t, mode, params, categories)
}

func search(ctx context.Context, t Target, mode string, params map[string]string, categories []int) ([]Release, error) {
	u, err := t.endpoint()
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("t", mode)
	for name, value := range params {
		q.Set(name, value)
	}
	if t.APIKey != "" {
		q.Set("apikey", t.APIKey)
	}
	cats := categories
	if len(cats) == 0 {
		cats = t.Categories
	}
	if len(cats) > 0 {
		strs := make([]string, len(cats))
		for i, c := range cats {
			strs[i] = strconv.Itoa(c)
		}
		q.Set("cat", strings.Join(strs, ","))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	client, err := t.client()
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("indexer unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("indexer returned HTTP %d", resp.StatusCode)
	}

	var rss rssResponse
	if err := xml.NewDecoder(resp.Body).Decode(&rss); err != nil {
		return nil, fmt.Errorf("unexpected response from indexer: %w", err)
	}

	releases := make([]Release, 0, len(rss.Channel.Items))
	for _, item := range rss.Channel.Items {
		releases = append(releases, releaseFromItem(item))
	}
	return releases, nil
}

func releaseFromItem(item rssItem) Release {
	r := Release{Title: item.Title, Size: item.Size, GUID: item.GUID, InfoURL: webURL(item.Comments)}
	var peers *int
	for _, a := range item.Attrs {
		n, err := strconv.ParseInt(a.Value, 10, 64)
		num := int(n)
		switch strings.ToLower(a.Name) {
		case "size":
			if err == nil {
				r.Size = n
			}
		case "seeders":
			if err == nil {
				r.Seeders = &num
			}
		case "peers":
			if err == nil {
				peers = &num
			}
		case "grabs":
			if err == nil {
				r.Grabs = &num
			}
		case "files":
			if err == nil {
				r.Files = &num
			}
		case "category":
			if err == nil {
				r.Categories = append(r.Categories, num)
			}
		case "imdb", "imdbid":
			if id, err := strconv.Atoi(strings.TrimPrefix(a.Value, "tt")); err == nil && id > 0 {
				r.ImdbID = fmt.Sprintf("tt%07d", id)
			}
		case "tmdbid":
			if err == nil {
				r.TmdbID = num
			}
		case "infohash":
			r.InfoHash = strings.ToLower(a.Value)
		case "downloadvolumefactor":
			// Radarr's flags: G_Freeleech, G_Halfleech and the two between.
			switch a.Value {
			case "0":
				r.IndexerFlags |= 1
			case "0.25":
				r.IndexerFlags |= 256
			case "0.5":
				r.IndexerFlags |= 2
			case "0.75":
				r.IndexerFlags |= 512
			}
		case "uploadvolumefactor":
			if a.Value == "2" {
				r.IndexerFlags |= 4
			}
		case "tag":
			switch strings.ToLower(a.Value) {
			case "internal":
				r.IndexerFlags |= 32
			case "scene":
				r.IndexerFlags |= 128
			}
		case "magneturl":
			if strings.HasPrefix(a.Value, "magnet:") {
				r.MagnetURL = a.Value
			}
		}
	}
	if peers != nil && r.Seeders != nil {
		leechers := max(*peers-*r.Seeders, 0)
		r.Leechers = &leechers
	}
	if item.Link != "" {
		r.DownloadURL = item.Link
	} else {
		r.DownloadURL = item.GUID
	}
	// A feed is third-party data: nothing but a web or magnet link may reach
	// an href.
	if strings.HasPrefix(r.DownloadURL, "magnet:") {
		if r.MagnetURL == "" {
			r.MagnetURL = r.DownloadURL
		}
	} else {
		r.DownloadURL = webURL(r.DownloadURL)
	}
	if r.InfoURL == "" {
		r.InfoURL = webURL(item.GUID)
	}
	if t, err := time.Parse(time.RFC1123Z, item.PubDate); err == nil {
		r.PublishDate = t
	}
	return r
}

// webURL returns s only if it is a plain web link.
func webURL(s string) string {
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return ""
}
