// Original Castrarium work -- not a port. See migration 0011's own comment for why only the
// cron schedule and last-run outcome are persisted here, everything else a job needs living in
// memory (internal/jobs.Scheduler).
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ScheduledJob is one job's persisted state.
type ScheduledJob struct {
	ID           string
	CronSchedule string
	LastRunAt    *time.Time
	LastRunError *string
	UpdatedAt    time.Time
}

// ErrScheduledJobNotFound is returned by ScheduledJobRepository's lookups when no row matches.
var ErrScheduledJobNotFound = errors.New("scheduled job not found")

// ScheduledJobRepository is Castrarium's only access path to the scheduled_jobs table.
type ScheduledJobRepository struct {
	pool *pgxpool.Pool
}

// NewScheduledJobRepository builds a ScheduledJobRepository backed by pool.
func NewScheduledJobRepository(pool *pgxpool.Pool) *ScheduledJobRepository {
	return &ScheduledJobRepository{pool: pool}
}

// GetOrCreate returns id's persisted row, inserting one seeded with defaultSchedule if this is
// the first time id has ever registered (first boot, or a newly-added job id). Safe to call every
// time a job registers at startup -- never overwrites an existing row's schedule, so an admin's
// earlier reschedule (UpdateSchedule) survives a restart.
func (r *ScheduledJobRepository) GetOrCreate(ctx context.Context, id, defaultSchedule string) (*ScheduledJob, error) {
	const stmt = `
		INSERT INTO scheduled_jobs (id, cron_schedule, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (id) DO UPDATE SET id = scheduled_jobs.id
		RETURNING id, cron_schedule, last_run_at, last_run_error, updated_at`
	row := r.pool.QueryRow(ctx, stmt, id, defaultSchedule)
	return scanScheduledJob(row)
}

// List returns every registered job's persisted state, ordered by id for a stable listing.
func (r *ScheduledJobRepository) List(ctx context.Context) ([]*ScheduledJob, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, cron_schedule, last_run_at, last_run_error, updated_at FROM scheduled_jobs ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("querying scheduled jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*ScheduledJob
	for rows.Next() {
		j, err := scanScheduledJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading scheduled jobs: %w", err)
	}
	return jobs, nil
}

// UpdateSchedule changes id's cron schedule. Returns ErrScheduledJobNotFound if id has never
// registered.
func (r *ScheduledJobRepository) UpdateSchedule(ctx context.Context, id, cronSchedule string) (*ScheduledJob, error) {
	const stmt = `
		UPDATE scheduled_jobs SET cron_schedule = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, cron_schedule, last_run_at, last_run_error, updated_at`
	row := r.pool.QueryRow(ctx, stmt, id, cronSchedule)
	return scanScheduledJob(row)
}

// RecordRun stores the outcome of id's most recent run. runErr is nil on success.
func (r *ScheduledJobRepository) RecordRun(ctx context.Context, id string, ranAt time.Time, runErr error) error {
	var errMsg *string
	if runErr != nil {
		msg := runErr.Error()
		errMsg = &msg
	}
	const stmt = `UPDATE scheduled_jobs SET last_run_at = $2, last_run_error = $3, updated_at = now() WHERE id = $1`
	tag, err := r.pool.Exec(ctx, stmt, id, ranAt, errMsg)
	if err != nil {
		return fmt.Errorf("recording scheduled job run for %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrScheduledJobNotFound
	}
	return nil
}

func scanScheduledJob(row pgx.Row) (*ScheduledJob, error) {
	var j ScheduledJob
	if err := row.Scan(&j.ID, &j.CronSchedule, &j.LastRunAt, &j.LastRunError, &j.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrScheduledJobNotFound
		}
		return nil, fmt.Errorf("scanning scheduled job: %w", err)
	}
	return &j, nil
}
