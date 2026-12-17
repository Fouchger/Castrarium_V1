//go:build integration

package integration

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/db/migrations"
	"github.com/Fouchger/Castrarium/internal/jobs"
)

func newSchedulerTestDeps(t *testing.T) *db.ScheduledJobRepository {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, "postgres://castrarium:castrarium@localhost:5433/castrarium_test?sslmode=disable")
	if err != nil {
		t.Skipf("postgres not reachable on :5433 (start deploy/docker/docker-compose.dev.yml first): %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("Migrate() returned error: %v", err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE TABLE scheduled_jobs"); err != nil {
		t.Fatalf("truncating scheduled_jobs table: %v", err)
	}

	return db.NewScheduledJobRepository(pool)
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(discardWriter{}, nil))
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }

func TestScheduler_RegisterSeedsDefaultScheduleAndLists(t *testing.T) {
	repo := newSchedulerTestDeps(t)
	sched := jobs.NewScheduler(repo, testLogger())
	ctx := context.Background()

	if err := sched.Register(ctx, jobs.Job{
		ID:              "test-job",
		Name:            "Test Job",
		DefaultSchedule: "@every 1h",
		Run:             func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	statuses, err := sched.List(ctx)
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if len(statuses) != 1 {
		t.Fatalf("List() = %d statuses, want 1", len(statuses))
	}
	got := statuses[0]
	if got.ID != "test-job" || got.Name != "Test Job" || got.CronSchedule != "@every 1h" {
		t.Errorf("status = %+v, want id/name/schedule to match registration", got)
	}
	if got.Running {
		t.Errorf("Running = true, want false before any run")
	}
	if got.Cancellable {
		t.Errorf("Cancellable = true, want false (no Cancel func)")
	}
	if got.NextRunAt == nil {
		t.Errorf("NextRunAt = nil, want a computed next run time")
	}
}

func TestScheduler_RunNowRecordsSuccessAndFailure(t *testing.T) {
	repo := newSchedulerTestDeps(t)
	sched := jobs.NewScheduler(repo, testLogger())
	ctx := context.Background()

	var calls int32
	if err := sched.Register(ctx, jobs.Job{
		ID:              "flaky-job",
		Name:            "Flaky Job",
		DefaultSchedule: "@every 1h",
		Run: func(context.Context) error {
			n := atomic.AddInt32(&calls, 1)
			if n == 1 {
				return errors.New("boom")
			}
			return nil
		},
	}); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	if err := sched.RunNow("flaky-job"); err != nil {
		t.Fatalf("RunNow() returned error: %v", err)
	}
	waitForCalls(t, &calls, 1)
	waitForStatus(t, sched, "flaky-job", func(s jobs.Status) bool {
		return s.LastRunAt != nil && s.LastRunError == "boom"
	})

	if err := sched.RunNow("flaky-job"); err != nil {
		t.Fatalf("second RunNow() returned error: %v", err)
	}
	waitForCalls(t, &calls, 2)
	waitForStatus(t, sched, "flaky-job", func(s jobs.Status) bool {
		return s.LastRunAt != nil && s.LastRunError == ""
	})
}

func TestScheduler_RunNowUnknownJobReturnsErrJobNotFound(t *testing.T) {
	repo := newSchedulerTestDeps(t)
	sched := jobs.NewScheduler(repo, testLogger())

	if err := sched.RunNow("does-not-exist"); !errors.Is(err, jobs.ErrJobNotFound) {
		t.Errorf("RunNow() error = %v, want ErrJobNotFound", err)
	}
}

func TestScheduler_CancelWithoutCancelFuncReturnsErrNotCancellable(t *testing.T) {
	repo := newSchedulerTestDeps(t)
	sched := jobs.NewScheduler(repo, testLogger())
	ctx := context.Background()

	if err := sched.Register(ctx, jobs.Job{
		ID:              "uncancellable-job",
		Name:            "Uncancellable Job",
		DefaultSchedule: "@every 1h",
		Run:             func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	if err := sched.Cancel("uncancellable-job"); !errors.Is(err, jobs.ErrNotCancellable) {
		t.Errorf("Cancel() error = %v, want ErrNotCancellable", err)
	}
}

func TestScheduler_RescheduleUpdatesScheduleAndRejectsInvalid(t *testing.T) {
	repo := newSchedulerTestDeps(t)
	sched := jobs.NewScheduler(repo, testLogger())
	ctx := context.Background()

	if err := sched.Register(ctx, jobs.Job{
		ID:              "reschedulable-job",
		Name:            "Reschedulable Job",
		DefaultSchedule: "@every 1h",
		Run:             func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}

	if err := sched.Reschedule(ctx, "reschedulable-job", "not a cron expression"); err == nil {
		t.Error("Reschedule() with an invalid expression returned no error")
	}

	if err := sched.Reschedule(ctx, "reschedulable-job", "0 3 * * *"); err != nil {
		t.Fatalf("Reschedule() returned error: %v", err)
	}

	statuses, err := sched.List(ctx)
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if statuses[0].CronSchedule != "0 3 * * *" {
		t.Errorf("CronSchedule = %q, want \"0 3 * * *\"", statuses[0].CronSchedule)
	}

	row, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("repo.List() returned error: %v", err)
	}
	if row[0].CronSchedule != "0 3 * * *" {
		t.Errorf("persisted CronSchedule = %q, want \"0 3 * * *\"", row[0].CronSchedule)
	}
}

func TestScheduler_RegisterReusesExistingScheduleAcrossRestart(t *testing.T) {
	repo := newSchedulerTestDeps(t)
	ctx := context.Background()

	first := jobs.NewScheduler(repo, testLogger())
	if err := first.Register(ctx, jobs.Job{
		ID:              "persistent-job",
		Name:            "Persistent Job",
		DefaultSchedule: "@every 1h",
		Run:             func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register() returned error: %v", err)
	}
	if err := first.Reschedule(ctx, "persistent-job", "0 4 * * *"); err != nil {
		t.Fatalf("Reschedule() returned error: %v", err)
	}

	// A fresh Scheduler simulates a process restart -- Register must pick up the
	// already-persisted schedule, not silently reset it back to DefaultSchedule.
	second := jobs.NewScheduler(repo, testLogger())
	if err := second.Register(ctx, jobs.Job{
		ID:              "persistent-job",
		Name:            "Persistent Job",
		DefaultSchedule: "@every 1h",
		Run:             func(context.Context) error { return nil },
	}); err != nil {
		t.Fatalf("Register() on the second scheduler returned error: %v", err)
	}

	statuses, err := second.List(ctx)
	if err != nil {
		t.Fatalf("List() returned error: %v", err)
	}
	if statuses[0].CronSchedule != "0 4 * * *" {
		t.Errorf("CronSchedule after simulated restart = %q, want the earlier reschedule to have survived", statuses[0].CronSchedule)
	}
}

func waitForCalls(t *testing.T, calls *int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(calls) >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("calls = %d after waiting, want >= %d", atomic.LoadInt32(calls), want)
}

func waitForStatus(t *testing.T, sched *jobs.Scheduler, id string, done func(jobs.Status) bool) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		statuses, err := sched.List(ctx)
		if err != nil {
			t.Fatalf("List() returned error: %v", err)
		}
		for _, s := range statuses {
			if s.ID == id && done(s) {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach the expected status after waiting", id)
}
