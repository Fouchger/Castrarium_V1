// Package jobs runs the registered background tasks on their schedules, and
// lets one be run or rescheduled: Settings > Jobs & Cache. When each last ran
// is kept by internal/core/sched, so a restart neither forgets nor postpones
// a task.
package jobs

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/Fouchger/Castrarium/internal/core/sched"
)

// RunFunc does one job run. It should block until the work is actually
// finished (even if it only kicks off a background goroutine elsewhere, as
// the Plex library scan job does) so Status().Running reflects real work in
// progress, not just this function's own return.
type RunFunc func(ctx context.Context)

// Store remembers each job's runs and schedule; sched.Store in the server.
type Store interface {
	Load(ctx context.Context, name string) (sched.Task, error)
	Started(ctx context.Context, name string, at time.Time) error
	Finished(ctx context.Context, name string, at, next time.Time, took time.Duration) error
	SetNext(ctx context.Context, name string, next time.Time) error
	SetCron(ctx context.Context, name, expression string) error
}

// Job is one registered, recurring background task.
type Job struct {
	ID       string
	Name     string
	Interval time.Duration // built-in, until a person sets a schedule
	Run      RunFunc

	mu        sync.Mutex
	store     Store
	spec      sched.Spec
	disabled  bool
	lastRunAt time.Time
	nextRunAt time.Time
	running   bool
	changed   chan struct{} // nextRunAt moved
}

// Status is a job's current state, as shown on the Jobs table.
type Status struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Running      bool       `json:"running"`
	NextRunAt    time.Time  `json:"nextRunAt"`
	LastRunAt    *time.Time `json:"lastRunAt,omitempty"`
	CronSchedule string     `json:"cronSchedule,omitempty"`
}

var (
	registryMu sync.Mutex
	registry   []*Job
)

// Register adds a job to the registry. Call during server startup, before
// StartAll.
func Register(id, name string, interval time.Duration, run RunFunc) *Job {
	j := &Job{
		ID: id, Name: name, Interval: interval, Run: run,
		spec: sched.Spec{Interval: interval}, nextRunAt: time.Now().Add(interval),
		changed: make(chan struct{}, 1),
	}
	registryMu.Lock()
	registry = append(registry, j)
	registryMu.Unlock()
	return j
}

// StartAll launches every registered job's recurring loop, taking up each
// one's schedule where store says it was left. A job whose schedule cannot be
// read runs on its built-in interval. ctx's cancellation stops them all (there
// is currently nothing that cancels it before process exit, so in practice
// they run for the server's lifetime).
func StartAll(ctx context.Context, store Store) {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, j := range registry {
		j.load(ctx, store, time.Now())
		go j.loop(ctx)
	}
}

func (j *Job) load(ctx context.Context, store Store, now time.Time) {
	task, err := store.Load(ctx, j.ID)
	if err != nil {
		log.Printf("job %s: reading its schedule: %v", j.ID, err)
		return
	}
	j.mu.Lock()
	j.store, j.disabled, j.lastRunAt = store, !task.Enabled, task.LastRunAt
	j.spec = task.Spec(j.Interval)
	j.nextRunAt = sched.FirstRun(j.spec, task.LastRunAt, now)
	next := j.nextRunAt
	j.mu.Unlock()
	j.note(store.SetNext(ctx, j.ID, next))
}

func (j *Job) note(err error) {
	if err != nil {
		log.Printf("job %s: saving its schedule: %v", j.ID, err)
	}
}

func (j *Job) loop(ctx context.Context) {
	for {
		j.mu.Lock()
		wait, disabled := time.Until(j.nextRunAt), j.disabled
		j.mu.Unlock()
		timer := time.NewTimer(wait)
		due := timer.C
		if disabled {
			due = nil
		}
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-j.changed:
			timer.Stop()
		case <-due:
			if !j.runNow(ctx) {
				// Already running by hand; that run sets the next time.
				j.mu.Lock()
				j.nextRunAt = j.spec.Next(time.Now())
				j.mu.Unlock()
			}
		}
	}
}

func (j *Job) wake() {
	select {
	case j.changed <- struct{}{}:
	default:
	}
}

// runNow runs the job, unless it is already running.
func (j *Job) runNow(ctx context.Context) bool {
	j.mu.Lock()
	if j.running {
		j.mu.Unlock()
		return false
	}
	j.running = true
	store := j.store
	j.mu.Unlock()

	start := time.Now()
	if store != nil {
		j.note(store.Started(ctx, j.ID, start))
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("job %s: recovered from panic: %v", j.ID, r)
		}
		end := time.Now()
		j.mu.Lock()
		j.running = false
		j.nextRunAt = j.spec.Next(end)
		// A run cut short by shutdown is not recorded, so it is run again.
		stopped := ctx.Err() != nil
		if !stopped {
			j.lastRunAt = end
		}
		next := j.nextRunAt
		j.mu.Unlock()
		if store != nil && !stopped {
			j.note(store.Finished(ctx, j.ID, end, next, end.Sub(start)))
		}
		j.wake()
	}()

	j.Run(ctx)
	return true
}

// RunNow triggers the job immediately, in the background, unless it is
// already running. Used by the Jobs table's "Run Now" button.
func (j *Job) RunNow() {
	go j.runNow(context.Background())
}

// SetSchedule gives the job a cron schedule of its own (six fields, seconds
// first); empty returns it to its built-in interval.
func (j *Job) SetSchedule(ctx context.Context, expression string) error {
	spec := sched.Spec{Interval: j.Interval}
	if expression != "" {
		parsed, err := sched.ParseCron(expression)
		if err != nil {
			return errors.Join(ErrBadSchedule, err)
		}
		spec = parsed
	}
	j.mu.Lock()
	store := j.store
	j.mu.Unlock()
	if store != nil {
		if err := store.SetCron(ctx, j.ID, expression); err != nil {
			return err
		}
	}
	j.mu.Lock()
	j.spec = spec
	j.nextRunAt = spec.Next(time.Now())
	next := j.nextRunAt
	j.mu.Unlock()
	if store != nil {
		j.note(store.SetNext(ctx, j.ID, next))
	}
	j.wake()
	return nil
}

// ErrBadSchedule marks a schedule SetSchedule refused.
var ErrBadSchedule = errors.New("invalid schedule")

// Status returns this job's current state.
func (j *Job) Status() Status {
	j.mu.Lock()
	defer j.mu.Unlock()
	status := Status{ID: j.ID, Name: j.Name, Running: j.running, NextRunAt: j.nextRunAt, CronSchedule: j.spec.Cron}
	if !j.lastRunAt.IsZero() {
		last := j.lastRunAt
		status.LastRunAt = &last
	}
	return status
}

// List returns every registered job's current status, in registration
// order.
func List() []Status {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make([]Status, len(registry))
	for i, j := range registry {
		out[i] = j.Status()
	}
	return out
}

// ByID finds a registered job, or nil.
func ByID(id string) *Job {
	registryMu.Lock()
	defer registryMu.Unlock()
	for _, j := range registry {
		if j.ID == id {
			return j
		}
	}
	return nil
}
