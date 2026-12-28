package httpapi

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
)

// bulkAddConcurrency bounds how many public indexers are tested at once --
// the same width handleTestAllIndexers already uses for its own worker
// pool, so a bulk add doesn't put noticeably more load on cfsolver-py (each
// test can itself take up to ~55s, see internal/cfsolver's maxTimeout) than
// testing every already-added indexer at once already does.
const bulkAddConcurrency = 4

// bulkAddJobTTL is how long a finished job's result stays in memory for
// the frontend to poll once more after it completes, before the sweep in
// startBulkAddJob's goroutine discards it.
const bulkAddJobTTL = 10 * time.Minute

// bulkAddResult is one catalog entry's outcome, in catalog order.
type bulkAddResult struct {
	CatalogID string `json:"catalogId"`
	Name      string `json:"name"`
	Added     bool   `json:"added"`
	Error     string `json:"error,omitempty"`
}

// bulkAddJob tracks one POST /bulk-add/start run so GET /bulk-add/{jobId}
// can report progress while it's still going.
type bulkAddJob struct {
	mu       sync.Mutex
	total    int
	done     int
	finished bool
	results  []bulkAddResult
	expires  time.Time
}

func (j *bulkAddJob) snapshot() bulkAddJobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	results := make([]bulkAddResult, len(j.results))
	copy(results, j.results)
	return bulkAddJobView{
		Total:    j.total,
		Done:     j.done,
		Finished: j.finished,
		Results:  results,
	}
}

func (j *bulkAddJob) report(res bulkAddResult) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.results = append(j.results, res)
	j.done++
}

func (j *bulkAddJob) finish() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.finished = true
	j.expires = time.Now().Add(bulkAddJobTTL)
}

type bulkAddJobView struct {
	Total    int             `json:"total"`
	Done     int             `json:"done"`
	Finished bool            `json:"finished"`
	Results  []bulkAddResult `json:"results"`
}

var (
	bulkAddJobsMu sync.Mutex
	bulkAddJobs   = map[string]*bulkAddJob{}
)

// sweepBulkAddJobs drops finished jobs whose TTL has passed -- called
// opportunistically whenever a new job starts, which is plenty for a
// picker action a user runs rarely and never concurrently with itself.
func sweepBulkAddJobs() {
	bulkAddJobsMu.Lock()
	defer bulkAddJobsMu.Unlock()
	now := time.Now()
	for id, j := range bulkAddJobs {
		j.mu.Lock()
		expired := j.finished && now.After(j.expires)
		j.mu.Unlock()
		if expired {
			delete(bulkAddJobs, id)
		}
	}
}

// addedCatalogIDs returns the settings.catalogId of every Cardigann-backed
// indexer already saved, so the bulk-add picker (like the Add Indexer list
// itself, #463) skips what's already added instead of erroring on a
// duplicate or silently doubling it up.
func addedCatalogIDs(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	list, err := db.ListIndexers(ctx, pool)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(list))
	for _, ix := range list {
		if id := cardigannSettingsOf(ix).CatalogID; id != "" {
			out[id] = true
		}
	}
	return out, nil
}

// publicCatalogEntriesNotAdded is the bulk-add picker's own candidate
// list: every public (#465 -- a private tracker needs credentials a bulk
// run has no way to collect) Cardigann catalog entry not already added,
// sorted by name for a stable, predictable run order.
func publicCatalogEntriesNotAdded(ctx context.Context, pool *pgxpool.Pool) ([]cardigann.CatalogEntry, error) {
	all, err := cardigann.ListCatalog()
	if err != nil {
		return nil, err
	}
	added, err := addedCatalogIDs(ctx, pool)
	if err != nil {
		return nil, err
	}
	out := make([]cardigann.CatalogEntry, 0, len(all))
	for _, e := range all {
		if e.Privacy == "public" && !added[e.ID] {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// handleStartBulkAddIndexers implements POST /api/v1/indexer/bulk-add/start
// (#465): tests every public catalog indexer not yet added, with Cloudflare
// bypass on, and adds (enabled, bypass on) whichever ones pass -- run as a
// background job, since a single test can take up to ~55s (see
// internal/cfsolver's maxTimeout) and ~28 public definitions in sequence
// would make this request itself time out.
func (s *Server) handleStartBulkAddIndexers(w http.ResponseWriter, r *http.Request) {
	entries, err := publicCatalogEntriesNotAdded(r.Context(), s.DB)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to list the indexer catalog.")
		return
	}

	sweepBulkAddJobs()
	jobID := uuid.NewString()
	job := &bulkAddJob{total: len(entries)}
	bulkAddJobsMu.Lock()
	bulkAddJobs[jobID] = job
	bulkAddJobsMu.Unlock()

	// The job outlives this request: it's driven from its own background
	// context, not r.Context(), which cancels as soon as this handler
	// returns.
	go runBulkAddJob(context.Background(), s.DB, job, entries)

	writeJSON(w, http.StatusAccepted, map[string]any{"jobId": jobID, "total": len(entries)})
}

func runBulkAddJob(ctx context.Context, pool *pgxpool.Pool, job *bulkAddJob, entries []cardigann.CatalogEntry) {
	defer job.finish()

	slots := make(chan struct{}, bulkAddConcurrency)
	var wg sync.WaitGroup
	for _, entry := range entries {
		wg.Add(1)
		slots <- struct{}{}
		go func(entry cardigann.CatalogEntry) {
			defer wg.Done()
			defer func() { <-slots }()
			job.report(testAndAddPublicIndexer(ctx, pool, entry))
		}(entry)
	}
	wg.Wait()
}

// testAndAddPublicIndexer tests entry the same way the Add Indexer
// dialog's own Test button would (same indexerBody.toIndexer +
// testIndexer path handleTestIndexerSettings uses, #465), and on success
// saves it exactly as handleCreateIndexer would, enabled with Cloudflare
// bypass on.
func testAndAddPublicIndexer(ctx context.Context, pool *pgxpool.Pool, entry cardigann.CatalogEntry) bulkAddResult {
	res := bulkAddResult{CatalogID: entry.ID, Name: entry.Name}
	body := indexerBody{
		Name:           entry.Name,
		Enabled:        true,
		Implementation: "cardigann",
		CatalogID:      entry.ID,
		UseCfsolver:    true,
	}
	ix, err := body.toIndexer()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	if err := testIndexer(ctx, pool, ix); err != nil {
		res.Error = err.Error()
		return res
	}
	if _, err := db.CreateIndexer(ctx, pool, ix); err != nil {
		res.Error = err.Error()
		return res
	}
	res.Added = true
	return res
}

// handleGetBulkAddIndexersJob implements GET /api/v1/indexer/bulk-add/{jobId}
// (#465): the picker polls this while handleStartBulkAddIndexers's
// background job runs, for its progress bar and final added/failed summary.
func (s *Server) handleGetBulkAddIndexersJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "jobId")
	bulkAddJobsMu.Lock()
	job, ok := bulkAddJobs[jobID]
	bulkAddJobsMu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "No such bulk-add job.")
		return
	}
	writeJSON(w, http.StatusOK, job.snapshot())
}
