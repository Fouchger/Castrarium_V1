// Package autosearch implements #246 (Phase 3 of #186): given a monitored
// movie with no file, search every enabled indexer for a matching release,
// pick the best one against the movie's quality profile, and grab it — the
// automatic counterpart to the manual "paste a download URL" grab that
// already existed (internal/httpapi.GrabMovieRelease).
//
// It runs on #244's job queue rather than inline: internal/jobs' periodic
// scan enqueues a task (EnqueueMovie) instead of blocking on indexer search;
// a search the user asks for runs as a command (MovieSearcher.SearchAndGrab).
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

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/jobqueue"
)

// TypeSearchMovie is the one task type this package registers: search,
// select and grab for a single movie.
const TypeSearchMovie = "movie:autosearch"

type searchPayload struct {
	MovieID int `json:"movieId"`
}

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

func enqueueMovie(q *jobqueue.Queue, p searchPayload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("autosearch: encoding payload: %w", err)
	}
	return q.Enqueue(asynq.NewTask(TypeSearchMovie, body), asynq.Unique(taskUniqueTTL))
}

// RegisterHandler wires TypeSearchMovie to the searcher. Call before
// queue.Start.
func RegisterHandler(q *jobqueue.Queue, s MovieSearcher) {
	q.RegisterHandler(TypeSearchMovie, func(ctx context.Context, t *asynq.Task) error {
		var p searchPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("autosearch: decoding payload: %w", err)
		}
		_, err := s.SearchAndGrab(ctx, p.MovieID, false)
		return err
	})
}
