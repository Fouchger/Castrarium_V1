package grabber

import (
	"encoding/xml"
	"net/http"
	"strconv"
	"strings"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/httpapi"
	"github.com/Fouchger/Castrarium/internal/indexers"
)

// torznabCaps is the minimal `t=caps` response a Torznab client checks
// before searching — just enough for cross-seed (and anything else that
// probes caps first) to recognize this as a real Torznab server.
type torznabCaps struct {
	XMLName  xml.Name `xml:"caps"`
	ServerEl struct {
		Title string `xml:"title,attr"`
	} `xml:"server"`
	Searching struct {
		Search struct {
			Available      string `xml:"available,attr"`
			SupportedParam string `xml:"supportedParams,attr"`
		} `xml:"search"`
	} `xml:"searching"`
}

type torznabRSS struct {
	XMLName    xml.Name       `xml:"rss"`
	Version    string         `xml:"version,attr"`
	TorznabXML string         `xml:"xmlns:torznab,attr"`
	Channel    torznabChannel `xml:"channel"`
}

type torznabChannel struct {
	Title string        `xml:"title"`
	Items []torznabItem `xml:"item"`
}

type torznabAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type torznabItem struct {
	Title    string        `xml:"title"`
	GUID     string        `xml:"guid"`
	Link     string        `xml:"link"`
	Comments string        `xml:"comments,omitempty"`
	PubDate  string        `xml:"pubDate,omitempty"`
	Size     int64         `xml:"size,omitempty"`
	Attrs    []torznabAttr `xml:"torznab:attr"`
}

// handleTorznabCaps implements GET /grabber/torznab/api?t=caps.
func (a *App) handleTorznabCaps(w http.ResponseWriter, r *http.Request) {
	if !a.checkTorznabAPIKey(w, r) {
		return
	}
	caps := torznabCaps{}
	caps.ServerEl.Title = "Castrarium Grabber"
	caps.Searching.Search.Available = "yes"
	caps.Searching.Search.SupportedParam = "q"
	writeTorznabXML(w, caps)
}

// handleTorznabSearch implements GET /grabber/torznab/api?t=search (and
// every other `t=*search` variant, treated identically for now — q is all
// this proxy needs to fan a query out across every indexer Castrarium
// already knows about): the single piece of infrastructure that makes
// "configure an indexer once, everything else just works" true for cross-
// seed (#389) or any other Torznab client pointed at this URL.
func (a *App) handleTorznabSearch(w http.ResponseWriter, r *http.Request) {
	if !a.checkTorznabAPIKey(w, r) {
		return
	}
	q := r.URL.Query()
	query := q.Get("q")
	var categories []int
	for _, part := range strings.Split(q.Get("cat"), ",") {
		if part == "" {
			continue
		}
		if n, err := strconv.Atoi(part); err == nil {
			categories = append(categories, n)
		}
	}
	// #350: forward the external client's own per-mode parameters (t=
	// mode plus season/ep/imdbid/tvdbid) to every indexer this fans out
	// to, same as handleIndexerFeed does for a single indexer's own feed.
	params := indexers.SearchParams{
		Mode:   q.Get("t"),
		Season: q.Get("season"),
		Ep:     q.Get("ep"),
		IMDBID: q.Get("imdbid"),
		TVDBID: q.Get("tvdbid"),
	}

	list, err := db.ListIndexers(r.Context(), a.DB)
	if err != nil {
		http.Error(w, "unable to list indexers", http.StatusInternalServerError)
		return
	}

	channel := torznabChannel{Title: "Castrarium Grabber"}
	for _, ix := range list {
		if !ix.Enabled {
			continue
		}
		releases, err := httpapi.SearchIndexer(r.Context(), a.DB, ix, query, categories, params)
		if err != nil {
			// One indexer failing (down, rate-limited, login expired)
			// shouldn't fail the whole merged search — the same tolerance
			// handleSearchIndexers gives each indexer's own panel.
			continue
		}
		for _, rel := range releases {
			channel.Items = append(channel.Items, torznabItemFromRelease(rel))
		}
	}

	writeTorznabXML(w, torznabRSS{
		Version:    "2.0",
		TorznabXML: "http://torznab.com/schemas/2015/feed",
		Channel:    channel,
	})
}

func torznabItemFromRelease(rel indexers.Release) torznabItem {
	item := torznabItem{
		Title:   rel.Title,
		GUID:    rel.GUID,
		Link:    rel.DownloadURL,
		PubDate: rel.PublishDate.Format(http.TimeFormat),
		Size:    rel.Size,
	}
	if rel.InfoURL != "" {
		item.Comments = rel.InfoURL
	}
	item.Attrs = append(item.Attrs, torznabAttr{Name: "size", Value: strconv.FormatInt(rel.Size, 10)})
	if rel.Seeders != nil {
		item.Attrs = append(item.Attrs, torznabAttr{Name: "seeders", Value: strconv.Itoa(*rel.Seeders)})
	}
	if rel.Leechers != nil {
		item.Attrs = append(item.Attrs, torznabAttr{Name: "peers", Value: strconv.Itoa(*rel.Leechers)})
	}
	if rel.MagnetURL != "" {
		item.Attrs = append(item.Attrs, torznabAttr{Name: "magneturl", Value: rel.MagnetURL})
	}
	for _, cat := range rel.Categories {
		item.Attrs = append(item.Attrs, torznabAttr{Name: "category", Value: strconv.Itoa(cat)})
	}
	return item
}

// checkTorznabAPIKey rejects a request whose apikey doesn't match the one
// Settings > Grabber > Torznab shows, writing a 401 and returning false if
// so. Every Torznab handler must call this first.
func (a *App) checkTorznabAPIKey(w http.ResponseWriter, r *http.Request) bool {
	want, err := db.EnsureGrabberTorznabAPIKey(r.Context(), a.DB)
	if err != nil {
		http.Error(w, "torznab api key unavailable", http.StatusInternalServerError)
		return false
	}
	if r.URL.Query().Get("apikey") != want {
		http.Error(w, "invalid apikey", http.StatusUnauthorized)
		return false
	}
	return true
}

func writeTorznabXML(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(v)
}
