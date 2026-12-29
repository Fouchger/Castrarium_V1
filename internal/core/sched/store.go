package sched

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Task is a task's row in the schedule table.
type Task struct {
	Enabled         bool
	IntervalMinutes int    // 0: not set
	Cron            string // empty: not set
	LastRunAt       time.Time
}

// Spec is the task's own schedule, or its built-in interval if it has none.
func (t Task) Spec(builtIn time.Duration) Spec {
	switch {
	case t.Cron != "":
		return Spec{Cron: t.Cron}
	case t.IntervalMinutes > 0:
		return Spec{Interval: time.Duration(t.IntervalMinutes) * time.Minute}
	}
	return Spec{Interval: builtIn}
}

// Store reads and writes the schedule table.
type Store struct{ Pool *pgxpool.Pool }

// Load returns a task's row, adding it if this is the first time the task is
// seen: it then counts as just run, as on a first install.
func (s Store) Load(ctx context.Context, name string) (Task, error) {
	var t Task
	var lastRun *time.Time
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO schedule (name, last_run_at) VALUES ($1, now())
		ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING enabled, COALESCE(interval_minutes, 0), COALESCE(cron, ''), last_run_at`,
		name).Scan(&t.Enabled, &t.IntervalMinutes, &t.Cron, &lastRun)
	if lastRun != nil {
		t.LastRunAt = *lastRun
	}
	return t, err
}

// Started records that a run has begun.
func (s Store) Started(ctx context.Context, name string, at time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE schedule SET last_started_at = $2 WHERE name = $1`, name, at)
	return err
}

// Finished records a completed run and when the next one is due.
func (s Store) Finished(ctx context.Context, name string, at, next time.Time, took time.Duration) error {
	_, err := s.Pool.Exec(ctx, `UPDATE schedule SET last_run_at = $2, next_run_at = $3, last_duration_ms = $4
		WHERE name = $1`, name, at, next, took.Milliseconds())
	return err
}

// SetNext records when a task is next due.
func (s Store) SetNext(ctx context.Context, name string, next time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE schedule SET next_run_at = $2 WHERE name = $1`, name, next)
	return err
}

// SetCron gives a task its own cron schedule; empty returns it to its
// built-in interval.
func (s Store) SetCron(ctx context.Context, name, expression string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE schedule SET cron = NULLIF($2, ''), interval_minutes = NULL
		WHERE name = $1`, name, expression)
	return err
}
