// Package grabber implements the Grabber module (#386): a Torznab-server
// endpoint wrapping every indexer already configured in Settings > Indexers
// (#388), a cross-seed engine (#389), a qbit_manage-style share-limit/
// cleanup engine (#390), and an IRC instant-grab engine (#391) — combined
// into one service so configuring an indexer once is all a user ever has
// to do. Run from cmd/grabber, a second binary of the same Go module as
// cmd/server, not a separate repo or database.
package grabber

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/jobqueue"
)

// App holds the Grabber service's shared dependencies — the same shape as
// internal/httpapi.Server, trimmed to what this module needs.
type App struct {
	DB    *pgxpool.Pool
	Queue *jobqueue.Queue
}

// New constructs an App ready to have its routes and job handlers wired up.
func New(pool *pgxpool.Pool, queue *jobqueue.Queue) *App {
	return &App{DB: pool, Queue: queue}
}

// RegisterJobs wires every asynq handler this service owns onto its Queue.
// Empty for now (#387); #389/#390's background engines register themselves
// here once built.
func (a *App) RegisterJobs() {
}

// Router builds the Grabber service's HTTP surface: a health check for
// Docker's healthcheck and the Settings > Grabber status panel today
// (#387), and the Torznab-server endpoint (#388) once it's registered.
func (a *App) Router() http.Handler {
	r := chi.NewRouter()
	r.Get("/health", a.handleHealth)
	r.Get("/torznab/api", a.handleTorznabAPI)
	return r
}

// handleTorznabAPI dispatches Torznab's single `/api` endpoint by its `t`
// query parameter: `caps` describes this server, everything else (search,
// tvsearch, movie, music, ...) is treated as a plain keyword search — this
// proxy only ever fans q out to every configured indexer, it doesn't yet
// have per-category search paths of its own to pick between.
func (a *App) handleTorznabAPI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("t") == "caps" {
		a.handleTorznabCaps(w, r)
		return
	}
	a.handleTorznabSearch(w, r)
}

// handleHealth reports whether this service can reach its own database —
// Docker's healthcheck (and therefore Settings > Downloaders' Running
// badge) should go unhealthy if it can't, the same signal every other
// container in this stack's healthcheck gives.
func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.Ping(r.Context()); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}
