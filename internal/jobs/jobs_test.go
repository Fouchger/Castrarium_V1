package jobs

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/core/sched"
)

type memory struct {
	mu       sync.Mutex
	task     sched.Task
	err      error
	next     time.Time
	finished int
}

func (m *memory) Load(context.Context, string) (sched.Task, error) { return m.task, m.err }
func (m *memory) Started(context.Context, string, time.Time) error { return nil }
func (m *memory) Finished(_ context.Context, _ string, at, next time.Time, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.task.LastRunAt, m.next = at, next
	m.finished++
	return nil
}
func (m *memory) SetNext(_ context.Context, _ string, next time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next = next
	return nil
}
func (m *memory) SetCron(_ context.Context, _, expression string) error {
	m.task.Cron = expression
	return nil
}

func newJob(run RunFunc) *Job {
	return Register("test-"+time.Now().Format(time.RFC3339Nano), "Test", 24*time.Hour, run)
}

func TestOverdueJobRunsSoonAfterStart(t *testing.T) {
	j := newJob(func(context.Context) {})
	now := time.Now()
	j.load(context.Background(), &memory{task: sched.Task{Enabled: true, LastRunAt: now.Add(-72 * time.Hour)}}, now)
	if wait := j.Status().NextRunAt.Sub(now); wait > 2*time.Minute {
		t.Fatalf("waits %v", wait)
	}

	j = newJob(func(context.Context) {})
	j.load(context.Background(), &memory{task: sched.Task{Enabled: true, LastRunAt: now.Add(-time.Hour)}}, now)
	if got, want := j.Status().NextRunAt, now.Add(23*time.Hour); !got.Equal(want) {
		t.Fatalf("next = %v, want %v: a restart must not postpone it", got, want)
	}
}

func TestRunsAreRecorded(t *testing.T) {
	ran := make(chan struct{}, 1)
	j := newJob(func(context.Context) { ran <- struct{}{} })
	store := &memory{task: sched.Task{Enabled: true}}
	j.load(context.Background(), store, time.Now())
	j.mu.Lock()
	j.nextRunAt = time.Now()
	j.mu.Unlock()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go j.loop(ctx)

	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("a due job did not run")
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		store.mu.Lock()
		done, next := store.finished, store.next
		store.mu.Unlock()
		if done == 1 && time.Until(next) > 23*time.Hour && j.Status().LastRunAt != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("finished %d times, next %v", done, next)
		}
	}
}

func TestSetSchedule(t *testing.T) {
	j := newJob(func(context.Context) {})
	store := &memory{task: sched.Task{Enabled: true, LastRunAt: time.Now()}}
	ctx := context.Background()
	j.load(ctx, store, time.Now())

	if err := j.SetSchedule(ctx, "* * * * * *"); !errors.Is(err, ErrBadSchedule) || store.task.Cron != "" {
		t.Fatalf("every second: %v, saved %q", err, store.task.Cron)
	}
	if err := j.SetSchedule(ctx, "0 */5 * * * *"); err != nil {
		t.Fatal(err)
	}
	if got := j.Status(); got.CronSchedule != "0 */5 * * * *" || time.Until(got.NextRunAt) > 5*time.Minute {
		t.Fatalf("status = %+v", got)
	}
	if err := j.SetSchedule(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got := j.Status(); got.CronSchedule != "" || time.Until(got.NextRunAt) < 23*time.Hour {
		t.Fatalf("after reset: %+v", got)
	}
}

func TestUnreadableScheduleKeepsTheInterval(t *testing.T) {
	j := newJob(func(context.Context) {})
	j.load(context.Background(), &memory{err: errors.New("down")}, time.Now())
	if wait := time.Until(j.Status().NextRunAt); wait < 23*time.Hour {
		t.Fatalf("waits %v", wait)
	}
}
