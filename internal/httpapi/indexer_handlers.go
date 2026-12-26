package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/go-chi/chi/v5"
)

// cardigannSettings is what a Cardigann-backed Indexer row stores in its
// opaque `settings` JSONB column (see db.Indexer's own doc comment).
type cardigannSettings struct {
	CatalogID   string `json:"catalogId"`
	UseCfsolver bool   `json:"useCfsolver"`
}

func cardigannSettingsOf(ix db.Indexer) cardigannSettings {
	var s cardigannSettings
	_ = json.Unmarshal(ix.Settings, &s) // zero value on malformed/empty JSON is fine: just means "no catalog id".
	return s
}

// SearchIndexer dispatches a search to the right backend for ix's
// Implementation, normalizing either one's results to indexers.Release so
// handleSearchIndexers doesn't need to care which engine produced them.
// Exported so internal/autosearch's periodic scan can use the same
// dispatch its manual-search counterpart does, via a function value passed
// in from cmd/server (same pattern as GrabFunc, and for the same reason:
// autosearch can't import this package without a cycle) — before #289,
// autosearch called indexers.Search directly and so never searched a
// Cardigann-backed indexer at all.
func SearchIndexer(ctx context.Context, ix db.Indexer, query string, categories []int) (releases []indexers.Release, err error) {
	// Every caller logs or returns this error, and it can quote the indexer key.
	defer func() { err = redact.Error(err) }()
	switch ix.Implementation {
	case models.IndexerImplementationCardigann:
		settings := cardigannSettingsOf(ix)
		def, err := cardigann.LoadByID(settings.CatalogID)
		if err != nil {
			return nil, err
		}
		var results []cardigann.Result
		if settings.UseCfsolver {
			results, err = cardigann.SearchViaCfsolver(ctx, def, cardigann.Query{Keywords: query})
		} else {
			results, err = cardigann.Search(ctx, def, cardigann.Query{Keywords: query}, nil)
		}
		if err != nil {
			return nil, err
		}
		return releasesFromCardigann(results), nil
	default:
		return indexers.Search(ctx, indexers.Target{
			BaseURL:    ix.BaseURL,
			APIPath:    ix.APIPath,
			APIKey:     ix.APIKey,
			Categories: ix.Categories,
		}, query, categories)
	}
}

// testIndexer dispatches a Test-button check to the right backend. Torznab
// has a real caps endpoint; Cardigann has none, so its "test" is a real
// search for a generic keyword — exercising the full fetch (including a
// cfsolver round-trip, if configured) and parse path, the same as a real
// search would, while tolerating zero matches as still a pass: a query
// with no hits doesn't mean the indexer is misconfigured.
const cardigannTestKeyword = "test"

func testIndexer(ctx context.Context, ix db.Indexer) (err error) {
	defer func() { err = redact.Error(err) }()
	if ix.Implementation == models.IndexerImplementationCardigann {
		_, err := SearchIndexer(ctx, ix, cardigannTestKeyword, nil)
		return err
	}
	return indexers.TestCaps(ctx, indexers.Target{
		BaseURL: ix.BaseURL,
		APIPath: ix.APIPath,
		APIKey:  ix.APIKey,
	})
}

// releasesFromCardigann normalizes cardigann.Result (free-text size/date,
// as scraped straight from each site's own HTML) to indexers.Release's
// typed shape. Size parsing supports the common KB/MB/GB/TB suffixes;
// anything else — and every site's own relative/free-text date format —
// is deliberately left as a zero value rather than guessed at: a generic
// date parser is tracked as part of issue #193's broader filter-pipeline
// work, not duplicated ad hoc here.
func releasesFromCardigann(results []cardigann.Result) []indexers.Release {
	out := make([]indexers.Release, len(results))
	for i, r := range results {
		out[i] = indexers.Release{
			Title:       r.Title,
			DownloadURL: r.Download,
			Size:        parseCardigannSize(r.Size),
		}
	}
	return out
}

func parseCardigannSize(s string) int64 {
	s = strings.TrimSpace(s)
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

// categoriesFromDefinition returns the numeric Torznab category ids a
// Cardigann definition's own category mapping declares, skipping any
// non-numeric id (a definition is not required to use purely numeric ids,
// though every bundled one today does).
func categoriesFromDefinition(def *cardigann.Definition) []int {
	out := make([]int, 0, len(def.Caps.CategoryMappings))
	for _, m := range def.Caps.CategoryMappings {
		if n, err := strconv.Atoi(m.ID); err == nil {
			out = append(out, n)
		}
	}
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
	if list == nil {
		list = []db.Indexer{}
	}
	writeJSON(w, http.StatusOK, list)
}

// handleGetIndexer implements GET /api/v1/indexer/{id}.
func (s *Server) handleGetIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	ix, err := db.GetIndexer(r.Context(), s.DB, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer.")
		return
	}
	writeJSON(w, http.StatusOK, ix)
}

type indexerBody struct {
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	Protocol       string   `json:"protocol"`
	Implementation string   `json:"implementation"`
	BaseURL        string   `json:"baseUrl"`
	APIPath        string   `json:"apiPath"`
	APIKey         string   `json:"apiKey"`
	CatalogID      string   `json:"catalogId"`
	UseCfsolver    bool     `json:"useCfsolver"`
	Categories     []int    `json:"categories"`
	Priority       int      `json:"priority"`
	Tags           []string `json:"tags"`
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
		settings, err := json.Marshal(cardigannSettings{CatalogID: b.CatalogID, UseCfsolver: b.UseCfsolver})
		if err != nil {
			return db.Indexer{}, err
		}
		categories := b.Categories
		if len(categories) == 0 {
			// The catalog-picker UI (#328) no longer collects a manual
			// categories list for Cardigann-backed indexers -- the
			// definition's own category mapping is the only one that
			// applies, so derive it instead of storing an empty list.
			categories = categoriesFromDefinition(def)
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
		if _, err := cardigann.LoadByID(b.CatalogID); err != nil {
			return "Unknown catalog indexer."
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

// handleTestIndexer implements POST /api/v1/indexer/{id}/test, mirroring
// Prowlarr's per-indexer "Test" button: exercises the indexer's own
// backend (Torznab's `caps` endpoint, or a real Cardigann search — see
// testIndexer) and records the attempt to history either way.
func (s *Server) handleTestIndexer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid indexer id.")
		return
	}
	ix, err := db.GetIndexer(r.Context(), s.DB, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Indexer not found.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexer.")
		return
	}

	start := time.Now()
	testErr := testIndexer(r.Context(), ix)
	elapsed := int(time.Since(start).Milliseconds())

	entry := db.IndexerHistoryEntry{
		IndexerID: ix.ID,
		EventType: models.IndexerHistoryEventTest,
		Success:   testErr == nil,
		ElapsedMs: elapsed,
	}
	if testErr != nil {
		entry.ErrorMessage = testErr.Error()
	}
	_ = db.RecordIndexerHistory(r.Context(), s.DB, entry)

	if testErr != nil {
		writeError(w, http.StatusBadGateway, testErr.Error())
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleSearchIndexers implements GET /api/v1/indexer/search, mirroring
// Prowlarr's Search page: queries every enabled indexer and merges results.
func (s *Server) handleSearchIndexers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := q.Get("query")
	var categories []int
	if catParam := q.Get("categories"); catParam != "" {
		for _, c := range strings.Split(catParam, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil {
				categories = append(categories, n)
			}
		}
	}

	list, err := db.ListIndexers(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve indexers.")
		return
	}

	type searchResult struct {
		IndexerID   int                 `json:"indexerId"`
		IndexerName string              `json:"indexerName"`
		Releases    []indexers.Release  `json:"releases"`
		Error       string              `json:"error,omitempty"`
	}
	results := make([]searchResult, 0, len(list))

	for _, ix := range list {
		if !ix.Enabled {
			continue
		}
		start := time.Now()
		releases, err := SearchIndexer(r.Context(), ix, query, categories)
		elapsed := int(time.Since(start).Milliseconds())

		entry := db.IndexerHistoryEntry{
			IndexerID:  ix.ID,
			EventType:  models.IndexerHistoryEventSearch,
			Query:      query,
			Categories: categories,
			Success:    err == nil,
			ElapsedMs:  elapsed,
		}
		// Always set Releases to a non-nil slice so the JSON field is never
		// "null": the frontend's per-indexer result panels index into it
		// directly without a null guard (#292).
		res := searchResult{IndexerID: ix.ID, IndexerName: ix.Name, Releases: []indexers.Release{}}
		if err != nil {
			entry.ErrorMessage = err.Error()
			res.Error = err.Error()
		} else {
			res.Releases = releases
		}
		_ = db.RecordIndexerHistory(r.Context(), s.DB, entry)
		results = append(results, res)
	}

	writeJSON(w, http.StatusOK, results)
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

	entries, total, err := db.ListIndexerHistory(r.Context(), s.DB, skip, take)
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
