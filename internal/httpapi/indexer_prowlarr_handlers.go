// The endpoints behind Prowlarr's Indexers, Stats, Search and History
// controls (https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md), over Castrarium's own indexers.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// indexerView is an indexer as the UI shows it: the stored row plus what its
// definition says about the site and its current failure state.
type indexerView struct {
	db.Indexer
	Description  string              `json:"description"`
	Language     string              `json:"language"`
	Privacy      string              `json:"privacy"`
	SiteURL      string              `json:"siteUrl"`
	Encoding     string              `json:"encoding"`
	SearchModes  map[string][]string `json:"searchModes"`
	CategoryTree []indexers.Category `json:"categoryTree"`
	Status       *db.IndexerFailure  `json:"status"`
	// SettingFields is the definition's credential/option fields (#383),
	// e.g. a private tracker's username/password -- the Edit Indexer modal
	// needs this to know which fields to show for an already-saved indexer,
	// where (unlike Add Indexer) no CatalogEntry is in hand.
	SettingFields []cardigann.SettingField `json:"settingFields,omitempty"`
	// SupportsInteractiveLogin mirrors cardigann.CatalogEntry's own field of
	// the same name, for the Edit Indexer modal (#481/#439), where no
	// CatalogEntry is in hand.
	SupportsInteractiveLogin bool `json:"supportsInteractiveLogin,omitempty"`
}

func viewOfIndexer(ix db.Indexer, failures map[int]db.IndexerFailure) indexerView {
	v := indexerView{Indexer: ix, SiteURL: ix.BaseURL, SearchModes: map[string][]string{}}
	categories := ix.Categories
	if ix.Implementation == models.IndexerImplementationCardigann {
		if def, err := cardigann.LoadByID(cardigannSettingsOf(ix).CatalogID); err == nil {
			v.Description, v.Language, v.Privacy = def.Description, def.Language, def.Type
			v.Encoding = "UTF-8"
			v.SiteURL = def.Links[0]
			v.SearchModes = def.Caps.Modes
			v.SettingFields = def.Settings
			v.SupportsInteractiveLogin = cardigann.SupportsInteractiveLogin(def)
			// Derived, so rows saved with the site's own ids display right.
			categories = definitionCategoryIDs(def)
		}
	} else {
		v.Description = "Any indexer that exposes a Torznab/Newznab-compatible API."
		v.Privacy = "private"
		v.SearchModes = map[string][]string{"search": {"q"}}
	}
	v.CategoryTree = indexers.CategoriesFor(categories)
	if f, ok := failures[ix.ID]; ok {
		v.Status = &f
	}
	return v
}

// handleListIndexerCategories implements GET /api/v1/indexer/categories.
func (s *Server) handleListIndexerCategories(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, indexers.StandardCategories())
}

// handleTestIndexerSettings implements POST /api/v1/indexer/test: the Test
// button in the Add/Edit dialog, which checks settings not yet saved.
func (s *Server) handleTestIndexerSettings(w http.ResponseWriter, r *http.Request) {
	var body indexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ix, err := body.toIndexer()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := testIndexer(r.Context(), s.DB, ix); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
}

type indexerTestResult struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// handleTestAllIndexers implements POST /api/v1/indexer/testall: every
// enabled indexer, a few at a time.
func (s *Server) handleTestAllIndexers(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListIndexers(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}
	list = slices.DeleteFunc(list, func(ix db.Indexer) bool { return !ix.Enabled })
	results := make([]indexerTestResult, len(list))
	slots := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, ix := range list {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			res := indexerTestResult{ID: ix.ID, Name: ix.Name, OK: true}
			if err := s.runIndexerTest(r.Context(), ix); err != nil {
				res.OK, res.Error = false, err.Error()
			}
			results[i] = res
		}()
	}
	wg.Wait()
	writeJSON(w, http.StatusOK, results)
}

type bulkIndexerBody struct {
	IDs       []int    `json:"ids"`
	Enabled   *bool    `json:"enabled"`
	Priority  *int     `json:"priority"`
	Tags      []string `json:"tags"`
	ApplyTags string   `json:"applyTags"` // "add", "remove" or "replace"
}

// applyBulkEdit changes only what the request names.
func applyBulkEdit(ix db.Indexer, b bulkIndexerBody) db.Indexer {
	if b.Enabled != nil {
		ix.Enabled = *b.Enabled
	}
	if b.Priority != nil {
		ix.Priority = *b.Priority
	}
	switch b.ApplyTags {
	case "replace":
		ix.Tags = b.Tags
	case "add":
		for _, t := range b.Tags {
			if !slices.Contains(ix.Tags, t) {
				ix.Tags = append(ix.Tags, t)
			}
		}
	case "remove":
		ix.Tags = slices.DeleteFunc(ix.Tags, func(t string) bool { return slices.Contains(b.Tags, t) })
	}
	return ix
}

// handleBulkEditIndexers implements PUT /api/v1/indexer/editor, Prowlarr's
// "Edit" and "Set Tags" in select mode.
func (s *Server) handleBulkEditIndexers(w http.ResponseWriter, r *http.Request) {
	var body bulkIndexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "At least one indexer id is required.")
		return
	}
	if body.Priority != nil && (*body.Priority < 1 || *body.Priority > 50) {
		writeError(w, http.StatusBadRequest, "Priority must be between 1 and 50.")
		return
	}
	for _, id := range body.IDs {
		ix, err := db.GetIndexer(r.Context(), s.DB, id)
		if errors.Is(err, db.ErrNotFound) {
			continue
		}
		if err == nil {
			_, err = db.UpdateIndexer(r.Context(), s.DB, id, applyBulkEdit(ix, body))
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Unable to update the indexers.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBulkDeleteIndexers implements DELETE /api/v1/indexer/editor.
func (s *Server) handleBulkDeleteIndexers(w http.ResponseWriter, r *http.Request) {
	var body bulkIndexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "At least one indexer id is required.")
		return
	}
	for _, id := range body.IDs {
		if err := db.DeleteIndexer(r.Context(), s.DB, id); err != nil && !errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, "Unable to delete the indexers.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleClearIndexerHistory implements DELETE /api/v1/indexer/history.
func (s *Server) handleClearIndexerHistory(w http.ResponseWriter, r *http.Request) {
	if err := db.ClearIndexerHistory(r.Context(), s.DB); err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to clear the history.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleIndexerStats implements GET /api/v1/indexer/stats.
func (s *Server) handleIndexerStats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, err := time.Parse(time.RFC3339, q.Get("startDate"))
	if err != nil {
		from = time.Unix(0, 0)
	}
	to, err := time.Parse(time.RFC3339, q.Get("endDate"))
	if err != nil {
		to = time.Now().Add(time.Hour)
	}
	ids := parseIDList(q.Get("indexers"))

	stats, err := db.IndexerStats(r.Context(), s.DB, from, to, ids)
	var hosts, agents []db.NamedCount
	if err == nil {
		hosts, err = db.IndexerStatsBy(r.Context(), s.DB, "host", from, to, ids)
	}
	if err == nil {
		agents, err = db.IndexerStatsBy(r.Context(), s.DB, "user_agent", from, to, ids)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer statistics.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"indexers": stats, "hosts": hosts, "userAgents": agents})
}

type indexerGrabBody struct {
	IndexerID   int    `json:"indexerId"`
	Title       string `json:"title"`
	DownloadURL string `json:"downloadUrl"`
}

// grabbableURL limits what Search will hand to qbittorrent.
func grabbableURL(u string) bool {
	return strings.HasPrefix(u, "magnet:") || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

// handleGrabIndexerRelease implements POST /api/v1/indexer/search/grab,
// Prowlarr's "Add to download client" on a Search result. It isn't tied to a
// library movie or episode, so it gets no category and no auto-import.
func (s *Server) handleGrabIndexerRelease(w http.ResponseWriter, r *http.Request) {
	var body indexerGrabBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Title == "" || !grabbableURL(body.DownloadURL) {
		writeError(w, http.StatusBadRequest, "title and a magnet or web downloadUrl are required.")
		return
	}
	ix, err := db.GetIndexer(r.Context(), s.DB, body.IndexerID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Indexer not found.")
		return
	}

	start := time.Now()
	err = addToDownloadClient(r.Context(), s.DB, ix, body.DownloadURL)
	entry := db.IndexerHistoryEntry{
		IndexerID: ix.ID, EventType: models.IndexerHistoryEventGrab, Source: models.IndexerSourceSearch,
		Title: body.Title, Success: err == nil, ElapsedMs: int(time.Since(start).Milliseconds()),
	}
	if err != nil {
		entry.ErrorMessage = err.Error()
	}
	_ = db.RecordIndexerHistory(r.Context(), s.DB, entry)
	if err != nil {
		writeError(w, http.StatusBadGateway, redact.String(err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// addToDownloadClient sends a release to qbittorrent, only over a working
// VPN tunnel (#275). For a login-gated Cardigann indexer (ix), qbittorrent
// has no session to fetch downloadURL itself, so this signs in and fetches
// the file over Castrarium's own session instead (#384) -- see
// sendReleaseToQbittorrentForIndexer.
func addToDownloadClient(ctx context.Context, pool *pgxpool.Pool, ix db.Indexer, downloadURL string) error {
	if !vpnTunnelHealthy(ctx) {
		return ErrVPNTunnelDown
	}
	client, err := qbittorrentClient(ctx)
	if err != nil {
		return ErrQbittorrentUnreachable
	}
	return sendReleaseToQbittorrentForIndexer(ctx, pool, client, ix, downloadURL, "")
}

// validFeedKey checks ?apikey= (or X-Api-Key) against either configured key.
func (s *Server) validFeedKey(r *http.Request) bool {
	key := r.URL.Query().Get("apikey")
	if key == "" {
		key = r.Header.Get("X-API-Key")
	}
	if key == "" {
		return false
	}
	matches := func(want string) bool {
		return want != "" && subtle.ConstantTimeCompare([]byte(key), []byte(want)) == 1
	}
	if matches(s.APIKey) {
		return true
	}
	settings, err := settingsapi.Get(r.Context(), s.DB)
	return err == nil && matches(settings.ApiKey)
}

func writeXML(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// feedError is the Newznab protocol's own error document.
func feedError(w http.ResponseWriter, status, code int, description string) {
	writeXML(w, status, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
		`<error code="`+strconv.Itoa(code)+`" description="`+description+`"/>`))
}

// handleIndexerFeed implements GET /api/v1/indexer/{id}/newznab, the
// Torznab/Newznab API for one indexer (Prowlarr's /{id}/api).
func (s *Server) handleIndexerFeed(w http.ResponseWriter, r *http.Request) {
	if !s.validFeedKey(r) {
		feedError(w, http.StatusUnauthorized, 100, "Invalid API Key")
		return
	}
	ix, ok := s.indexerFromPath(w, r)
	if !ok {
		return
	}
	if !ix.Enabled {
		feedError(w, http.StatusGone, 410, "Indexer is disabled")
		return
	}
	view := viewOfIndexer(ix, nil)
	q := r.URL.Query()
	switch q.Get("t") {
	case "caps":
		body, err := indexers.CapsXML(ix.Name, view.CategoryTree)
		if err != nil {
			feedError(w, http.StatusInternalServerError, 900, "Unable to build capabilities")
			return
		}
		writeXML(w, http.StatusOK, body)
	case "", "search", "tvsearch", "movie", "music", "book":
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		categories := parseIDList(q.Get("cat"))
		releases, err := s.queryIndexer(r.Context(), ix, q.Get("q"), categories, feedSearchParams(q), db.IndexerHistoryEntry{
			Source: models.IndexerSourceFeed, Host: host, UserAgent: r.UserAgent(),
		})
		if err != nil {
			feedError(w, http.StatusBadGateway, 900, "Indexer query failed")
			return
		}
		body, err := indexers.FeedXML(ix.Name, releases)
		if err != nil {
			feedError(w, http.StatusInternalServerError, 900, "Unable to build the feed")
			return
		}
		writeXML(w, http.StatusOK, body)
	default:
		feedError(w, http.StatusBadRequest, 202, "No such function")
	}
}

// feedSearchParams reads a Torznab tvsearch/movie-style client's own
// per-mode query parameters (#350) off the feed request -- season, ep,
// imdbid and tvdbid, the parameters Sonarr/Radarr themselves query a
// Torznab indexer with (q's own "t" is the mode: "tvsearch", "movie", ...;
// "" and "search" both mean a plain keyword search, same as q.Get("t")
// already is everywhere else this handler uses it). Forwarded unchanged to
// SearchIndexer, which threads them into cardigann.Query (so a
// search.inputs template can read them) and indexers.SearchWithParams (so
// a proxied native-Torznab indexer gets them too) -- see #350's tracking
// comment: previously nothing parsed these at all.
func feedSearchParams(q url.Values) indexers.SearchParams {
	return indexers.SearchParams{
		Mode:   q.Get("t"),
		Season: q.Get("season"),
		Ep:     q.Get("ep"),
		IMDBID: q.Get("imdbid"),
		TVDBID: q.Get("tvdbid"),
	}
}
