// Package firstrun implements #201's application-wide first-run setup wizard: a registration
// point any domain package can use to contribute a step (title, description, a live completion
// check) without this package -- or the wizard itself -- needing to know about that domain.
// Today's one registered step (media server connection) is wired in by internal/app; a later
// milestone (Indexers, Movies, ...) registers its own the same way, not by reopening this
// package. (A metadata-provider step was deliberately not added -- see internal/app's own
// comment on why a TMDB key can never actually be missing by first-run time in this app's one
// real deployment path.)
package firstrun

import (
	"context"
	"sync"
)

// Step is one page of the first-run wizard. Completed is called live on every status check --
// there is no separate "step completion" state to track or get out of sync with the underlying
// condition (e.g. whether a media server is actually configured).
type Step struct {
	ID          string
	Title       string
	Description string
	Completed   func(ctx context.Context) (bool, error)
}

// Registry holds every registered Step, in registration order.
type Registry struct {
	mu    sync.Mutex
	steps []Step
}

// NewRegistry builds an empty Registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// Register adds step. Safe to call from multiple domain packages during startup.
func (r *Registry) Register(step Step) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps = append(r.steps, step)
}

// Steps returns every registered step, in registration order. The returned slice is a copy --
// callers must not mutate it to add/remove steps, use Register for that.
func (r *Registry) Steps() []Step {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Step(nil), r.steps...)
}
