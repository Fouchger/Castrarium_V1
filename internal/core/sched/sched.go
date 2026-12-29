// Package sched is the persisted schedule: when each task last ran and when it
// is due again, so a restart neither forgets nor postpones it (#571).
package sched

import (
	"errors"
	"math/rand/v2"
	"time"

	"github.com/robfig/cron/v3"
)

// Six fields, seconds first, as Seerr's job schedules are written.
var parser = cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// An overdue task waits this long after start, plus up to overdueJitter, so
// that everything overdue does not start at once.
const (
	overdueDelay  = 30 * time.Second
	overdueJitter = time.Minute
)

// Spec is how often a task runs: a cron expression, or else an interval.
type Spec struct {
	Interval time.Duration
	Cron     string
}

// Next is when a task which ran at after is due again.
func (s Spec) Next(after time.Time) time.Time {
	if s.Cron != "" {
		if schedule, err := parser.Parse(s.Cron); err == nil {
			return schedule.Next(after)
		}
	}
	return after.Add(s.Interval)
}

// ParseCron checks a schedule entered by a person: valid, and never more often
// than once a minute.
func ParseCron(expression string) (Spec, error) {
	schedule, err := parser.Parse(expression)
	if err != nil {
		return Spec{}, err
	}
	at := schedule.Next(time.Now())
	if at.IsZero() {
		return Spec{}, errors.New("the schedule never runs")
	}
	// Enough runs to pass every minute of an hour.
	for range 120 {
		next := schedule.Next(at)
		if next.IsZero() {
			break
		}
		if next.Sub(at) < time.Minute {
			return Spec{}, errors.New("a task may not run more than once a minute")
		}
		at = next
	}
	return Spec{Cron: expression}, nil
}

// FirstRun is when a task runs after start, given when it last ran: on time,
// or shortly after start when it is overdue.
func FirstRun(spec Spec, lastRun, now time.Time) time.Time {
	if due := spec.Next(lastRun); due.After(now) {
		return due
	}
	return now.Add(overdueDelay + rand.N(overdueJitter))
}
