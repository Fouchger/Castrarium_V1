package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// cardigannSettings is what a Cardigann-backed Indexer row stores in its
// opaque `settings` JSONB column (see db.Indexer's own doc comment).
// Config holds a private tracker's stored credentials/options (#383),
// keyed by each of the definition's `settings` entry names -- typically
// "username"/"password" -- and is unused for a public (login-less)
// definition.
type cardigannSettings struct {
	CatalogID   string            `json:"catalogId"`
	UseCfsolver bool              `json:"useCfsolver"`
	Config      map[string]string `json:"config,omitempty"`
}

func cardigannSettingsOf(ix db.Indexer) cardigannSettings {
	var s cardigannSettings
	_ = json.Unmarshal(ix.Settings, &s) // zero value on malformed/empty JSON is fine: just means "no catalog id".
	return s
}

// SearchIndexer dispatches a search to the right backend for ix's
// Implementation, normalizing either one's results to indexers.Release so
// handleSearchIndexers doesn't need to care which engine produced them.
// params (#350) carries the caller's per-mode query parameters (season/ep/
// imdbid/tvdbid, and the t= mode itself) -- zero value for a caller with
// none, e.g. a plain keyword search; see indexers.SearchParams' own doc
// comment for what forwards where.
// Exported so internal/autosearch's periodic scan can use the same
// dispatch its manual-search counterpart does, via a function value passed
// in from cmd/server (same pattern as GrabFunc, and for the same reason:
// autosearch can't import this package without a cycle) — before #289,
// autosearch called indexers.Search directly and so never searched a
// Cardigann-backed indexer at all.
func SearchIndexer(ctx context.Context, pool *pgxpool.Pool, ix db.Indexer, query string, categories []int, params indexers.SearchParams) (releases []indexers.Release, err error) {
	// Every caller logs or returns this error, and it can quote the indexer key.
	defer func() { err = redact.Error(err) }()
	proxy, err := resolveIndexerProxy(ctx, pool, ix)
	if err != nil {
		return nil, err
	}
	switch ix.Implementation {
	case models.IndexerImplementationCardigann:
		settings := cardigannSettingsOf(ix)
		def, err := cardigann.LoadByID(settings.CatalogID)
		if err != nil {
			return nil, err
		}
		q := cardigann.Query{Keywords: query, Categories: categories, SearchParams: params}
		// A setting the admin never touched (e.g. Sort/Order on a
		// definition that only just gained them, #531) still renders as
		// its own Default rather than empty.
		config := cardigann.DefaultedConfig(def, settings.Config)
		var results []cardigann.Result
		switch {
		case def.Login != nil && settings.UseCfsolver:
			// A login-gated indexer that's also Cloudflare-protected
			// (#438): the challenge-solve and the login session need to
			// share one client, not run one after the other separately.
			results, err = cardigann.SearchWithLoginViaCfsolver(ctx, def, q, config, proxy)
		case def.Login != nil:
			client, cerr := proxiedClient(proxy)
			if cerr != nil {
				return nil, cerr
			}
			results, err = cardigann.SearchWithLogin(ctx, def, q, config, client)
		case settings.UseCfsolver:
			results, err = cardigann.SearchViaCfsolver(ctx, def, q, config, proxy)
		default:
			client, cerr := proxiedClient(proxy)
			if cerr != nil {
				return nil, cerr
			}
			results, err = cardigann.Search(ctx, def, q, config, client)
		}
		if err != nil {
			return nil, err
		}
		releases = releasesFromCardigann(def, results)
	default:
		if releases, err = indexers.SearchWithParams(ctx, indexers.Target{
			BaseURL:    ix.BaseURL,
			APIPath:    ix.APIPath,
			APIKey:     ix.APIKey,
			Categories: ix.Categories,
			Proxy:      proxy,
		}, query, categories, params); err != nil {
			return nil, err
		}
	}
	// Most of the catalog's search paths ask the site itself to sort by
	// seeders, descending (#530); a Torznab indexer's own ordering can't be
	// asked for the same way, and some Cardigann sites have no server-side
	// sort at all. Sorting here, once, covers every implementation and
	// every site, whether or not it already did its own sort -- a release
	// with no known seeder count sorts last, not first, since it's the
	// least certain to be worth grabbing (see #528).
	sortReleasesBySeeders(releases)
	return releases, nil
}

// sortReleasesBySeeders orders releases by seeders descending, stable so
// releases already tied on seeders (including every one with an unknown
// count) keep whatever order the indexer itself returned them in.
func sortReleasesBySeeders(releases []indexers.Release) {
	sort.SliceStable(releases, func(i, j int) bool {
		si, sj := releases[i].Seeders, releases[j].Seeders
		if si == nil {
			return false
		}
		if sj == nil {
			return true
		}
		return *si > *sj
	})
}

// testIndexer dispatches a Test-button check to the right backend. Torznab
// has a real caps endpoint; Cardigann has none, so its "test" is a real
// search for a generic keyword — exercising the full fetch (including a
// cfsolver round-trip, if configured) and parse path, the same as a real
// search would, while tolerating zero matches as still a pass: a query
// with no hits doesn't mean the indexer is misconfigured.
const cardigannTestKeyword = "test"

func testIndexer(ctx context.Context, pool *pgxpool.Pool, ix db.Indexer) (err error) {
	defer func() { err = redact.Error(err) }()
	if ix.Implementation == models.IndexerImplementationCardigann {
		_, err := SearchIndexer(ctx, pool, ix, cardigannTestKeyword, nil, indexers.SearchParams{})
		return err
	}
	proxy, err := resolveIndexerProxy(ctx, pool, ix)
	if err != nil {
		return err
	}
	return indexers.TestCaps(ctx, indexers.Target{
		BaseURL: ix.BaseURL,
		APIPath: ix.APIPath,
		APIKey:  ix.APIKey,
		Proxy:   proxy,
	})
}

// releasesFromCardigann normalizes cardigann.Result (free-text size/date,
// as scraped straight from each site's own HTML) to indexers.Release's
// typed shape. A site's links are usually relative to the site itself, so
// they are resolved against the definition's base link -- left relative,
// a browser would resolve them against Castrarium and 404.
func releasesFromCardigann(def *cardigann.Definition, results []cardigann.Result) []indexers.Release {
	categories := definitionCategoryIDs(def)
	// One category list per definition can't say which category a given row
	// is in, so only claim one when there is just one.
	if len(categories) != 1 {
		categories = nil
	}
	out := make([]indexers.Release, len(results))
	for i, r := range results {
		details := siteLink(def, r.Details)
		download := siteLink(def, r.Download)
		if download == "" {
			download = details
		}
		seeders, leechers := r.Seeders, r.Leechers
		out[i] = indexers.Release{
			Title:       r.Title,
			DownloadURL: download,
			Size:        parseCardigannSize(r.Size),
			PublishDate: parseCardigannDate(r.Date),
			GUID:        details,
			Categories:  categories,
		}
		if _, ok := def.Search.Fields["seeders"]; ok {
			out[i].Seeders = &seeders
		}
		if _, ok := def.Search.Fields["leechers"]; ok {
			out[i].Leechers = &leechers
		}
		if strings.HasPrefix(details, "http") {
			out[i].InfoURL = details
		}
		if strings.HasPrefix(download, "magnet:") {
			out[i].MagnetURL = download
		}
	}
	return out
}

// siteLink resolves a scraped href against the site, dropping anything that
// isn't a web or magnet link (scraped pages are untrusted).
func siteLink(def *cardigann.Definition, href string) string {
	href = strings.TrimSpace(href)
	if href == "" || len(def.Links) == 0 {
		return ""
	}
	if strings.HasPrefix(href, "magnet:") {
		return href
	}
	base, err := url.Parse(def.Links[0])
	if err != nil {
		return ""
	}
	ref, err := url.Parse(href)
	if err != nil {
		return ""
	}
	abs := base.ResolveReference(ref)
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return ""
	}
	return abs.String()
}

// parseCardigannDate reads the absolute date formats the bundled sites print;
// relative or localized ones are left unknown rather than guessed at.
func parseCardigannDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006/01/02 15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", time.RFC1123Z, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func parseCardigannSize(s string) int64 {
	s = strings.TrimSpace(s)
	// A JSON-response definition's size field (TorrentLeech, #383) is
	// already a plain byte count rather than a formatted "9.11 GB" string.
	if bytes, err := strconv.ParseInt(s, 10, 64); err == nil {
		return bytes
	}
	fields := strings.Fields(s)
	if len(fields) != 2 {
		return 0
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	var multiplier float64
	switch strings.ToUpper(fields[1]) {
	case "B":
		multiplier = 1
	case "KB", "KIB":
		multiplier = 1 << 10
	case "MB", "MIB":
		multiplier = 1 << 20
	case "GB", "GIB":
		multiplier = 1 << 30
	case "TB", "TIB":
		multiplier = 1 << 40
	default:
		return 0
	}
	return int64(value * multiplier)
}

// catalogEntry is what GET /api/v1/indexer/catalog actually serves: one
// bundled Cardigann site definition, or one of the two "Generic
// Torznab"/"Generic Newznab" pseudo-entries below -- mirroring Prowlarr's
// own Add Indexer dialog, whose catalog mixes real per-site definitions
// with those two generic, manually-configured entries (see its own "in
// addition to any indexer that uses the Newznab/Torznab standard" notice).
// Kind tells the frontend which per-site config dialog to render: the
// generic entries have no Cardigann definition behind them at all, so they
// go through the existing manual baseUrl/apiPath/apiKey form instead of a
// Cardigann catalogId.
type catalogEntry struct {
	cardigann.CatalogEntry
	Kind string `json:"kind"` // "cardigann" or "generic"
}

// genericCatalogEntries are Castrarium's own manually-configured indexer
// types, presented as catalog entries so Add Indexer is a single unified
// flow instead of a separate "pick from catalog" vs. "fill in a Torznab
// URL" choice -- same as Prowlarr's.
var genericCatalogEntries = []catalogEntry{
	{
		CatalogEntry: cardigann.CatalogEntry{
			ID:          "generic-torznab",
			Name:        "Generic Torznab",
			Description: "Any indexer that exposes a Torznab-compatible API.",
			Protocol:    models.IndexerProtocolTorrent,
			Categories:  []string{}, // never nil: encodes as JSON "[]", not "null", for the frontend's own [].
		},
		Kind: "generic",
	},
	{
		CatalogEntry: cardigann.CatalogEntry{
			ID:          "generic-newznab",
			Name:        "Generic Newznab",
			Description: "Any indexer that exposes a Newznab-compatible API.",
			Protocol:    models.IndexerProtocolUsenet,
			Categories:  []string{},
		},
		Kind: "generic",
	},
}

// handleListIndexerCatalog implements GET /api/v1/indexer/catalog: the
// bundled Cardigann site definitions (internal/cardigann/catalog/*.yml)
// plus the two generic Torznab/Newznab entries above, for Prowlarr-style
// searchable/filterable "choose a site" picker when adding an indexer.
func (s *Server) handleListIndexerCatalog(w http.ResponseWriter, r *http.Request) {
	cardigannEntries, err := cardigann.ListCatalog()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to list the indexer catalog.")
		return
	}
	entries := make([]catalogEntry, 0, len(cardigannEntries)+len(genericCatalogEntries))
	entries = append(entries, genericCatalogEntries...)
	for _, e := range cardigannEntries {
		entries = append(entries, catalogEntry{CatalogEntry: e, Kind: "cardigann"})
	}
	writeJSON(w, http.StatusOK, entries)
}

// definitionCategoryIDs returns the standard Newznab/Torznab ids for the
// category names a definition maps to (its own numeric ids are the site's,
// which mean nothing outside that site).
func definitionCategoryIDs(def *cardigann.Definition) []int {
	seen := map[int]bool{}
	out := []int{}
	for _, m := range def.Caps.CategoryMappings {
		if id := indexers.CategoryID(m.Cat); id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

// handleListIndexers implements GET /api/v1/indexer, mirroring Prowlarr's
// Indexers list page.
func (s *Server) handleListIndexers(w http.ResponseWriter, r *http.Request) {
	list, err := db.ListIndexers(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}
	failures, err := db.IndexerFailures(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}
	views := make([]indexerView, len(list))
	for i, ix := range list {
		views[i] = viewOfIndexer(ix, failures)
	}
	writeJSON(w, http.StatusOK, views)
}

// handleGetIndexer implements GET /api/v1/indexer/{id}.
func (s *Server) handleGetIndexer(w http.ResponseWriter, r *http.Request) {
	ix, ok := s.indexerFromPath(w, r)
	if !ok {
		return
	}
	failures, err := db.IndexerFailures(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer.")
		return
	}
	writeJSON(w, http.StatusOK, viewOfIndexer(ix, failures))
}

// indexerFromPath loads the {id} indexer, writing the error response itself
// when it can't.
func (s *Server) indexerFromPath(w http.ResponseWriter, r *http.Request) (db.Indexer, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return db.Indexer{}, false
	}
	ix, err := db.GetIndexer(r.Context(), s.DB, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return db.Indexer{}, false
		}
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer.")
		return db.Indexer{}, false
	}
	return ix, true
}

type indexerBody struct {
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	Protocol       string   `json:"protocol"`
	Implementation string   `json:"implementation"`
	BaseURL        string   `json:"baseUrl"`
	APIPath        string   `json:"apiPath"`
	APIKey         string   `json:"apiKey"`
	CatalogID      string            `json:"catalogId"`
	UseCfsolver    bool              `json:"useCfsolver"`
	Config         map[string]string `json:"config,omitempty"`
	Categories     []int             `json:"categories"`
	Priority       int               `json:"priority"`
	Tags           []string          `json:"tags"`
	// SeedRatio/SeedTime (#349), MinimumSeeders (#528): see db.Indexer's
	// own doc comment.
	SeedRatio      *float64          `json:"seedRatio,omitempty"`
	SeedTime       *int              `json:"seedTime,omitempty"`
	MinimumSeeders *int              `json:"minimumSeeders,omitempty"`
}

func (b indexerBody) implementation() string {
	if b.Implementation == "" {
		return models.IndexerImplementationTorznab
	}
	return b.Implementation
}

func (b indexerBody) toIndexer() (db.Indexer, error) {
	priority := b.Priority
	if priority == 0 {
		priority = 25
	}

	if b.implementation() == models.IndexerImplementationCardigann {
		def, err := cardigann.LoadByID(b.CatalogID)
		if err != nil {
			return db.Indexer{}, err
		}
		settings, err := json.Marshal(cardigannSettings{CatalogID: b.CatalogID, UseCfsolver: b.UseCfsolver, Config: b.Config})
		if err != nil {
			return db.Indexer{}, err
		}
		categories := b.Categories
		if len(categories) == 0 {
			// The catalog-picker UI (#328) no longer collects a manual
			// categories list for Cardigann-backed indexers -- the
			// definition's own category mapping is the only one that
			// applies, so derive it instead of storing an empty list.
			categories = definitionCategoryIDs(def)
		}
		return db.Indexer{
			Name:           b.Name,
			Enabled:        b.Enabled,
			Protocol:       models.IndexerProtocolTorrent, // every Cardigann catalog entry today is a torrent tracker.
			Implementation: models.IndexerImplementationCardigann,
			BaseURL:        def.Links[0],
			Categories:     categories,
			Priority:       priority,
			Tags:           b.Tags,
			SeedRatio:      b.SeedRatio,
			SeedTime:       b.SeedTime,
			MinimumSeeders: b.MinimumSeeders,
			Settings:       settings,
		}, nil
	}

	apiPath := b.APIPath
	if apiPath == "" {
		apiPath = "/api"
	}
	return db.Indexer{
		Name:           b.Name,
		Enabled:        b.Enabled,
		Protocol:       b.Protocol,
		Implementation: models.IndexerImplementationTorznab,
		BaseURL:        strings.TrimSpace(b.BaseURL),
		APIPath:        apiPath,
		APIKey:         b.APIKey,
		Categories:     b.Categories,
		Priority:       priority,
		Tags:           b.Tags,
		SeedRatio:      b.SeedRatio,
		SeedTime:       b.SeedTime,
		MinimumSeeders: b.MinimumSeeders,
	}, nil
}

func (b indexerBody) validate() string {
	if strings.TrimSpace(b.Name) == "" {
		return "An indexer name is required."
	}
	switch b.implementation() {
	case models.IndexerImplementationCardigann:
		if strings.TrimSpace(b.CatalogID) == "" {
			return "A catalog indexer is required."
		}
		def, err := cardigann.LoadByID(b.CatalogID)
		if err != nil {
			return "Unknown catalog indexer."
		}
		for _, setting := range def.Settings {
			if setting.Required && strings.TrimSpace(b.Config[setting.Name]) == "" {
				return fmt.Sprintf("%s is required for %s.", setting.Label, def.Name)
			}
		}
	case models.IndexerImplementationTorznab:
		if b.Protocol != models.IndexerProtocolTorrent && b.Protocol != models.IndexerProtocolUsenet {
			return "Protocol must be 'torrent' or 'usenet'."
		}
		if strings.TrimSpace(b.BaseURL) == "" {
			return "A base URL is required."
		}
	default:
		return "Unknown indexer implementation."
	}
	return ""
}

// handleCreateIndexer implements POST /api/v1/indexer, mirroring Prowlarr's
// "Add Indexer" flow.
func (s *Server) handleCreateIndexer(w http.ResponseWriter, r *http.Request) {
	var body indexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	toCreate, err := body.toIndexer()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ix, err := db.CreateIndexer(r.Context(), s.DB, toCreate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to create indexer.")
		return
	}
	writeJSON(w, http.StatusCreated, ix)
}

// handleUpdateIndexer implements PUT /api/v1/indexer/{id}.
func (s *Server) handleUpdateIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	var body indexerBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if msg := body.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	toUpdate, err := body.toIndexer()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ix, err := db.UpdateIndexer(r.Context(), s.DB, id, toUpdate)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to update indexer.")
		return
	}
	writeJSON(w, http.StatusOK, ix)
}

// handleDeleteIndexer implements DELETE /api/v1/indexer/{id}.
func (s *Server) handleDeleteIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	if err := db.DeleteIndexer(r.Context(), s.DB, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to delete indexer.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// runIndexerTest tests a saved indexer and records the attempt to history.
func (s *Server) runIndexerTest(ctx context.Context, ix db.Indexer) error {
	start := time.Now()
	testErr := testIndexer(ctx, s.DB, ix)
	entry := db.IndexerHistoryEntry{
		IndexerID: ix.ID,
		EventType: models.IndexerHistoryEventQuery,
		Source:    models.IndexerSourceTest,
		Success:   testErr == nil,
		ElapsedMs: int(time.Since(start).Milliseconds()),
	}
	if testErr != nil {
		entry.ErrorMessage = testErr.Error()
	}
	_ = db.RecordIndexerHistory(ctx, s.DB, entry)
	return testErr
}

// handleTestIndexer implements POST /api/v1/indexer/{id}/test, mirroring
// Prowlarr's per-indexer "Test" button.
func (s *Server) handleTestIndexer(w http.ResponseWriter, r *http.Request) {
	ix, ok := s.indexerFromPath(w, r)
	if !ok {
		return
	}
	if err := s.runIndexerTest(r.Context(), ix); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleSearchIndexers implements GET /api/v1/indexer/search, mirroring
// Prowlarr's Search page: queries every enabled indexer (or just those in
// indexerIds) and returns each one's results.
func (s *Server) handleSearchIndexers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := q.Get("query")
	categories := parseIDList(q.Get("categories"))
	wanted := map[int]bool{}
	for _, id := range parseIDList(q.Get("indexerIds")) {
		wanted[id] = true
	}

	list, err := db.ListIndexers(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}

	type searchResult struct {
		IndexerID   int                `json:"indexerId"`
		IndexerName string             `json:"indexerName"`
		Protocol    string             `json:"protocol"`
		Releases    []indexers.Release `json:"releases"`
		Error       string             `json:"error,omitempty"`
	}
	results := make([]searchResult, 0, len(list))

	for _, ix := range list {
		if !ix.Enabled || (len(wanted) > 0 && !wanted[ix.ID]) {
			continue
		}
		releases, err := s.queryIndexer(r.Context(), ix, query, categories, indexers.SearchParams{}, db.IndexerHistoryEntry{Source: models.IndexerSourceSearch})
		// Always set Releases to a non-nil slice so the JSON field is never
		// "null": the frontend's per-indexer result panels index into it
		// directly without a null guard (#292).
		res := searchResult{IndexerID: ix.ID, IndexerName: ix.Name, Protocol: ix.Protocol, Releases: []indexers.Release{}}
		if err != nil {
			res.Error = err.Error()
		} else if releases != nil {
			res.Releases = releases
		}
		results = append(results, res)
	}

	writeJSON(w, http.StatusOK, results)
}

// queryIndexer searches one indexer and records the query to history; entry
// carries who asked (source, host, user agent). params (#350) is the
// caller's own per-mode query parameters, forwarded to SearchIndexer
// unchanged.
func (s *Server) queryIndexer(ctx context.Context, ix db.Indexer, query string, categories []int, params indexers.SearchParams, entry db.IndexerHistoryEntry) ([]indexers.Release, error) {
	start := time.Now()
	releases, err := SearchIndexer(ctx, s.DB, ix, query, categories, params)
	entry.IndexerID = ix.ID
	entry.EventType = models.IndexerHistoryEventQuery
	entry.Query = query
	entry.Categories = categories
	entry.Success = err == nil
	entry.ElapsedMs = int(time.Since(start).Milliseconds())
	entry.Results = len(releases)
	if err != nil {
		entry.ErrorMessage = err.Error()
	}
	_ = db.RecordIndexerHistory(ctx, s.DB, entry)
	return releases, err
}

// parseIDList reads a comma-separated list of numbers, skipping anything else.
func parseIDList(s string) []int {
	var out []int
	for _, part := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// handleListIndexerHistory implements GET /api/v1/indexer/history, mirroring
// Prowlarr's History page.
func (s *Server) handleListIndexerHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	take, _ := strconv.Atoi(q.Get("take"))
	if take < 1 {
		take = 50
	}
	skip, _ := strconv.Atoi(q.Get("skip"))
	filter := db.IndexerHistoryFilter{EventType: q.Get("eventType"), Ascending: q.Get("sortDirection") == "ascending"}
	filter.IndexerID, _ = strconv.Atoi(q.Get("indexerId"))
	if v, err := strconv.ParseBool(q.Get("success")); err == nil {
		filter.Success = &v
	}

	entries, total, err := db.ListIndexerHistory(r.Context(), s.DB, filter, skip, take)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer history.")
		return
	}
	if entries == nil {
		entries = []db.IndexerHistoryEntry{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"pageInfo": map[string]int{
			"page":    skip/take + 1,
			"pages":   (total + take - 1) / take,
			"results": total,
		},
		"results": entries,
	})
}
