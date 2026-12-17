// Original Castrarium work -- not a port, though its shape (register/list/run-now/cancel/
// reschedule) deliberately mirrors real Seerr's own job settings routes
// (server/routes/settings/index.ts, server/job/schedule.ts, read this session at
// seerr-team/seerr commit 18a90b4ed962cc56abc9087e305da5c18a3c7275) for #133 -- no code from
// those files is copied; Seerr's own scheduler is a flat array of ad hoc job literals, each
// supplying its own optional running()/cancelFn() closures, where this one tracks running-state
// and cancellation generically for every job, needing no boilerplate per job.
//
// Package jobs is Castrarium's background job scheduler: register a named, cron-scheduled
// function once at startup: Register (fast; never changes once built); drive it with Start/Stop;
// inspect or act on it from the Jobs settings tab (#133) via List/RunNow/Cancel/Reschedule.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/Fouchger/Castrarium/internal/db"
)

// Job is one unit of scheduled work.
type Job struct {
	// ID is stable and persisted (db.ScheduledJob.ID) -- never rename an existing job's ID,
	// that would orphan its stored schedule/run history as a new row instead of reusing it.
	ID string
	// Name is the admin-facing label shown on the Jobs settings tab.
	Name string
	// DefaultSchedule is the cron expression (robfig/cron standard 5-field format) used the
	// first time this job ID registers. An admin's later Reschedule call overrides it in
	// storage; this default is never consulted again after that first row exists.
	DefaultSchedule string
	// Run performs the job's actual work. Errors are recorded (db.ScheduledJobRepository.
	// RecordRun) and logged, not surfaced to whatever triggered the run (the cron tick, or an
	// admin's RunNow) -- there is no caller there to return an error to.
	Run func(ctx context.Context) error
	// Cancel, if non-nil, lets a currently-running Run call be asked to stop early. Nil means
	// this job doesn't support cancellation (true of every job registered today -- see #133's
	// own tracking issue for why there's nothing yet that needs it).
	Cancel func()
}

// ErrJobNotFound is returned by Scheduler methods naming a job ID that was never registered.
var ErrJobNotFound = errors.New("job not found")

// ErrNotCancellable is returned by Cancel when the named job has no Cancel function, or isn't
// currently running.
var ErrNotCancellable = errors.New("job is not cancellable")

// Status is one job's current state, for the Jobs settings tab.
type Status struct {
	ID           string
	Name         string
	CronSchedule string
	NextRunAt    *time.Time
	LastRunAt    *time.Time
	LastRunError string
	Running      bool
	Cancellable  bool
}

type registeredJob struct {
	job     Job
	entryID cron.EntryID
	// schedule is kept alongside entryID so NextRunAt (List) can be computed directly via
	// schedule.Next(time.Now()), rather than reading cron.Entry(entryID).Next -- that field is
	// only populated once Start has run at least one scheduler tick (robfig/cron computes it
	// lazily inside its own run loop), which would otherwise make List report no next-run time
	// at all for the brief window between Register and the first Start tick.
	schedule cron.Schedule
	mu       sync.Mutex
	running  bool
}

// Scheduler owns every registered Job's cron entry and run-state. The zero value is not usable;
// build one with NewScheduler.
type Scheduler struct {
	cron   *cron.Cron
	repo   *db.ScheduledJobRepository
	logger *slog.Logger

	mu   sync.RWMutex
	jobs map[string]*registeredJob
	// order preserves registration order for List, since map iteration order isn't stable --
	// matters for the UI showing jobs in the same order every time, not for correctness.
	order []string
}

// NewScheduler builds a Scheduler backed by repo for persistence. Call Register for each job
// before Start.
func NewScheduler(repo *db.ScheduledJobRepository, logger *slog.Logger) *Scheduler {
	return &Scheduler{
		cron:   cron.New(),
		repo:   repo,
		logger: logger,
		jobs:   make(map[string]*registeredJob),
	}
}

// Register loads (or creates, seeded with job.DefaultSchedule) job's persisted schedule and adds
// it to the cron runner. Call before Start; Register after Start is not supported (the cron
// runner's own goroutine may already be ticking).
func (s *Scheduler) Register(ctx context.Context, job Job) error {
	row, err := s.repo.GetOrCreate(ctx, job.ID, job.DefaultSchedule)
	if err != nil {
		return fmt.Errorf("loading schedule for job %s: %w", job.ID, err)
	}

	schedule, err := cron.ParseStandard(row.CronSchedule)
	if err != nil {
		return fmt.Errorf("parsing schedule %q for job %s: %w", row.CronSchedule, job.ID, err)
	}

	rj := &registeredJob{job: job, schedule: schedule}
	rj.entryID = s.cron.Schedule(schedule, cron.FuncJob(func() { s.run(rj) }))

	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = rj
	s.order = append(s.order, job.ID)
	return nil
}

// Start begins running registered jobs on their schedules. Non-blocking (the cron runner has its
// own goroutine).
func (s *Scheduler) Start() { s.cron.Start() }

// Stop halts the cron runner, waiting for any in-progress run to finish.
func (s *Scheduler) Stop() { <-s.cron.Stop().Done() }

func (s *Scheduler) run(rj *registeredJob) {
	rj.mu.Lock()
	if rj.running {
		rj.mu.Unlock()
		s.logger.Warn("skipped job tick: previous run still in progress", "job", rj.job.ID)
		return
	}
	rj.running = true
	rj.mu.Unlock()
	defer func() {
		rj.mu.Lock()
		rj.running = false
		rj.mu.Unlock()
	}()

	ctx := context.Background()
	s.logger.Info("job starting", "job", rj.job.ID)
	runErr := rj.job.Run(ctx)
	if runErr != nil {
		s.logger.Error("job failed", "job", rj.job.ID, "error", runErr)
	} else {
		s.logger.Info("job finished", "job", rj.job.ID)
	}
	if err := s.repo.RecordRun(ctx, rj.job.ID, time.Now(), runErr); err != nil {
		s.logger.Error("recording job run", "job", rj.job.ID, "error", err)
	}
}

// List returns every registered job's current state, in registration order.
func (s *Scheduler) List(ctx context.Context) ([]Status, error) {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*db.ScheduledJob, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	statuses := make([]Status, 0, len(s.order))
	for _, id := range s.order {
		rj := s.jobs[id]
		row := byID[id]

		rj.mu.Lock()
		running := rj.running
		rj.mu.Unlock()

		status := Status{
			ID:          id,
			Name:        rj.job.Name,
			Running:     running,
			Cancellable: rj.job.Cancel != nil,
		}
		if row != nil {
			status.CronSchedule = row.CronSchedule
			status.LastRunAt = row.LastRunAt
			if row.LastRunError != nil {
				status.LastRunError = *row.LastRunError
			}
		}
		next := rj.schedule.Next(time.Now())
		if !next.IsZero() {
			status.NextRunAt = &next
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// RunNow triggers id's Run immediately, in a new goroutine (non-blocking) -- the same code path
// a cron tick would have taken, including the overlap guard and run-recording. Returns
// ErrJobNotFound if id was never registered.
func (s *Scheduler) RunNow(id string) error {
	s.mu.RLock()
	rj, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return ErrJobNotFound
	}
	go s.run(rj)
	return nil
}

// Cancel asks id's currently-running Run to stop early. Returns ErrJobNotFound if id was never
// registered, or ErrNotCancellable if it has no Cancel function or isn't currently running.
func (s *Scheduler) Cancel(id string) error {
	s.mu.RLock()
	rj, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return ErrJobNotFound
	}
	rj.mu.Lock()
	running := rj.running
	rj.mu.Unlock()
	if rj.job.Cancel == nil || !running {
		return ErrNotCancellable
	}
	rj.job.Cancel()
	return nil
}

// Reschedule validates cronSchedule (robfig/cron's standard 5-field parser) and, if valid,
// persists it and replaces id's cron entry. Returns ErrJobNotFound if id was never registered.
func (s *Scheduler) Reschedule(ctx context.Context, id, cronSchedule string) error {
	schedule, err := cron.ParseStandard(cronSchedule)
	if err != nil {
		return fmt.Errorf("invalid cron schedule %q: %w", cronSchedule, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rj, ok := s.jobs[id]
	if !ok {
		return ErrJobNotFound
	}

	if _, err := s.repo.UpdateSchedule(ctx, id, cronSchedule); err != nil {
		if errors.Is(err, db.ErrScheduledJobNotFound) {
			return ErrJobNotFound
		}
		return err
	}

	s.cron.Remove(rj.entryID)
	rj.entryID = s.cron.Schedule(schedule, cron.FuncJob(func() { s.run(rj) }))
	rj.schedule = schedule
	return nil
}
