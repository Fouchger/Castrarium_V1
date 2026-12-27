// Package autosearch implements #246 (Phase 3 of #186): given a monitored
// movie with no file, search every enabled indexer for a matching release,
// pick the best one against the movie's quality profile, and grab it — the
// automatic counterpart to the manual "paste a download URL" grab that
// already existed (internal/httpapi.GrabMovieRelease).
//
// It runs on #244's job queue rather than inline: internal/jobs' periodic
// scan and the Wanted page's manual "Search" button both just enqueue a
// task (EnqueueMovie) instead of blocking on indexer search.
//
// The actual hand-off to qbittorrent is a GrabFunc passed into
// RegisterHandler rather than an import of internal/httpapi, so that
// package can import this one (to enqueue a search) without a cycle.
package autosearch

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// TypeSearchMovie is the one task type this package registers: search,
// select and grab for a single movie.
const TypeSearchMovie = "movie:autosearch"

type searchPayload struct {
	MovieID int `json:"movieId"`
	// Manual is a search the user asked for, which skips the availability
	// check as Radarr's does.
	Manual bool `json:"manual,omitempty"`
}

// GrabFunc hands a selected release to the existing grab path
// (internal/httpapi.GrabMovieRelease) — see the package doc comment for
// why this is a function value instead of a direct import.
type GrabFunc func(ctx context.Context, movieID int, downloadURL, title, indexerName string) error

// SearchFunc dispatches a search to the right backend for an indexer
// (internal/httpapi.SearchIndexer) — same function-value pattern as
// GrabFunc, and for the same reason: without it, this package had no way
// to reach Cardigann indexers and called the Torznab-only indexers.Search
// for every one of them regardless of Implementation (#289).
type SearchFunc func(ctx context.Context, ix db.Indexer, query string, categories []int) ([]indexers.Release, error)

// taskUniqueTTL bounds how long asynq.Unique rejects a second enqueue of
// the same task type+payload: comfortably longer than either auto-search
// interval (cmd/server) so the hourly scan and a manual "Search" click
// can't both queue up a redundant run of the same movie/episode while one
// is still in flight (#289) -- a search+grab normally finishes in well
// under this.
const taskUniqueTTL = 2 * time.Hour

// EnqueueMovie submits a search+grab task for one movie. Both the manual
// "Search" trigger (internal/httpapi) and the periodic scan (cmd/server)
// call this rather than searching inline.
func EnqueueMovie(q *jobqueue.Queue, movieID int) error {
	return enqueueMovie(q, searchPayload{MovieID: movieID})
}

// EnqueueMovieManual is EnqueueMovie for a search the user asked for.
func EnqueueMovieManual(q *jobqueue.Queue, movieID int) error {
	return enqueueMovie(q, searchPayload{MovieID: movieID, Manual: true})
}

func enqueueMovie(q *jobqueue.Queue, p searchPayload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("autosearch: encoding payload: %w", err)
	}
	return q.Enqueue(asynq.NewTask(TypeSearchMovie, body), asynq.Unique(taskUniqueTTL))
}

// RegisterHandler wires TypeSearchMovie to a handler that searches,
// selects and grabs for the task's movie. Call before queue.Start.
func RegisterHandler(q *jobqueue.Queue, pool *pgxpool.Pool, search SearchFunc, grab GrabFunc) {
	q.RegisterHandler(TypeSearchMovie, func(ctx context.Context, t *asynq.Task) error {
		var p searchPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("autosearch: decoding payload: %w", err)
		}
		return searchAndGrab(ctx, pool, p.MovieID, p.Manual, search, grab)
	})
}

func searchAndGrab(ctx context.Context, pool *pgxpool.Pool, movieID int, manual bool, search SearchFunc, grab GrabFunc) error {
	movie, err := db.GetMovieLibraryEntry(ctx, pool, movieID)
	if err != nil {
		return fmt.Errorf("autosearch: loading movie %d: %w", movieID, err)
	}
	// A movie already has a file is still worth searching when that file's
	// quality is below its profile's cutoff (see issue #263) -- it's just
	// no longer a "missing" search, but a quality-upgrade one.
	wantsUpgrade := movie.HasFile && models.IsCutoffUnmet(movie.FileQuality, movie.QualityCutoff)
	if !movie.Monitored || (movie.HasFile && !wantsUpgrade) {
		// Not an error — the file may have arrived, monitoring been turned
		// off, or the cutoff already met, between enqueue and this task
		// actually running.
		applog.Infof("AutoSearch", "skipping %q: no longer wanted", movie.Title)
		return nil
	}

	if !manual && movie.MinimumAvailability != "announced" {
		details, err := tmdb.GetMovieDetails(movie.TmdbID)
		if err != nil {
			return fmt.Errorf("autosearch: release dates of %q: %w", movie.Title, err)
		}
		cinema := details.TheatricalDate
		if cinema == "" {
			cinema = details.ReleaseDate
		}
		if !isAvailable(movie.MinimumAvailability, releaseDates{InCinemas: cinema, Digital: details.DigitalDate, Physical: details.PhysicalDate}, time.Now()) {
			applog.Infof("AutoSearch", "skipping %q: not yet available", movie.Title)
			return nil
		}
	}

	indexerList, err := db.ListIndexers(ctx, pool)
	if err != nil {
		return fmt.Errorf("autosearch: listing indexers: %w", err)
	}

	// Include the year in the query the same way a person searching by
	// hand would type it — it helps indexers that do their own relevance
	// ranking narrow to the right release even before #246's own
	// title/year check below runs.
	query := movie.Title
	if movie.Year > 0 {
		query = fmt.Sprintf("%s %d", movie.Title, movie.Year)
	}

	var candidates []candidate
	for _, ix := range indexerList {
		if !ix.Enabled {
			continue
		}
		releases, err := search(ctx, ix, query, nil)
		if err != nil {
			// One indexer being down shouldn't fail the whole search —
			// log and keep checking the rest, same as
			// handleSearchIndexers does for the manual search.
			applog.Warnf("AutoSearch", "searching %s for %q: %v", ix.Name, movie.Title, err)
			continue
		}
		for _, rel := range releases {
			candidates = append(candidates, candidate{release: rel, indexerName: ix.Name})
		}
	}

	best, ok := selectBestRelease(movie, candidates)
	if !ok {
		applog.Infof("AutoSearch", "no matching release for %q (%d indexers, %d candidates)", movie.Title, len(indexerList), len(candidates))
		return nil
	}

	if err := grab(ctx, movieID, best.release.DownloadURL, best.release.Title, best.indexerName); err != nil {
		return fmt.Errorf("autosearch: grabbing %q from %s: %w", best.release.Title, best.indexerName, err)
	}
	applog.Infof("AutoSearch", "grabbed %q from %s for %q", best.release.Title, best.indexerName, movie.Title)
	return nil
}
