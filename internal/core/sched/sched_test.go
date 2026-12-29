package sched

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
)

func TestFirstRun(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	daily := Spec{Interval: 24 * time.Hour}

	if got, want := FirstRun(daily, now.Add(-time.Hour), now), now.Add(23*time.Hour); !got.Equal(want) {
		t.Errorf("not yet due: %v, want %v", got, want)
	}
	for range 100 {
		if wait := FirstRun(daily, now.Add(-48*time.Hour), now).Sub(now); wait < overdueDelay || wait >= 2*time.Minute {
			t.Fatalf("overdue task waits %v, want under two minutes", wait)
		}
	}
	// A cron task missed while stopped is overdue too.
	if wait := FirstRun(Spec{Cron: "0 0 3 * * *"}, now.Add(-24*time.Hour), now).Sub(now); wait >= 2*time.Minute {
		t.Errorf("missed cron run waits %v", wait)
	}
}

func TestParseCron(t *testing.T) {
	for _, ok := range []string{"0 */5 * * * *", "0 0 3 * * *", "0 30 1 */7 * *", "0 0 */6 * * *"} {
		if _, err := ParseCron(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "*/5 * * * *", "* * * * * *", "0,30 * * * * *", "0 0 0 30 2 *", "nonsense"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestStore(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn)
	must(t, err)
	defer pool.Close()
	must(t, db.Migrate(ctx, pool))
	_, err = pool.Exec(ctx, `DELETE FROM schedule WHERE name = 'sched-test'`)
	must(t, err)
	store := Store{Pool: pool}

	task, err := store.Load(ctx, "sched-test")
	must(t, err)
	if !task.Enabled || time.Since(task.LastRunAt) > time.Minute || task.Spec(time.Hour).Interval != time.Hour {
		t.Fatalf("new task = %+v", task)
	}

	ran := time.Now().Add(-time.Hour).Truncate(time.Second)
	must(t, store.Started(ctx, "sched-test", ran))
	must(t, store.Finished(ctx, "sched-test", ran, ran.Add(time.Hour), time.Second))
	must(t, store.SetNext(ctx, "sched-test", ran.Add(time.Hour)))
	must(t, store.SetCron(ctx, "sched-test", "0 0 3 * * *"))
	task, err = store.Load(ctx, "sched-test")
	must(t, err)
	if !task.LastRunAt.Equal(ran) || task.Spec(time.Hour).Cron != "0 0 3 * * *" {
		t.Fatalf("task after a run = %+v", task)
	}
	must(t, store.SetCron(ctx, "sched-test", ""))
	task, err = store.Load(ctx, "sched-test")
	must(t, err)
	if task.Cron != "" {
		t.Fatalf("cron not reset: %+v", task)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
