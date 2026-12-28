package connect

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
)

var ErrNotFound = errors.New("connection not found")

const columns = `id, name, implementation, movies, series, triggers, include_health_warnings, tags, settings`

func scan(row pgx.Row) (Connection, error) {
	var c Connection
	var tags []int32
	err := row.Scan(&c.ID, &c.Name, &c.Implementation, &c.Movies, &c.Series, &c.Triggers, &c.IncludeHealthWarnings, &tags, &c.Settings)
	c.Tags = []int{}
	for _, t := range tags {
		c.Tags = append(c.Tags, int(t))
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}

// List returns every connection by name.
func List(ctx context.Context, pool *pgxpool.Pool) ([]Connection, error) {
	rows, err := pool.Query(ctx, `SELECT `+columns+` FROM connection ORDER BY lower(name), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func Get(ctx context.Context, pool *pgxpool.Pool, id int) (Connection, error) {
	return scan(pool.QueryRow(ctx, `SELECT `+columns+` FROM connection WHERE id = $1`, id))
}

// Save creates the connection, or updates the one with its id.
func Save(ctx context.Context, pool *pgxpool.Pool, c Connection) (Connection, error) {
	p, _ := Find(c.Implementation)
	// Only the triggers the provider supports are kept.
	triggers := []string{}
	for _, t := range AllTriggers {
		if slices.Contains(c.Triggers, t) && p.Supports(t) {
			triggers = append(triggers, t)
		}
	}
	if c.Tags == nil {
		c.Tags = []int{}
	}
	if c.Settings == nil {
		c.Settings = Settings{}
	}
	args := []any{c.Name, c.Implementation, c.Movies, c.Series, triggers, c.IncludeHealthWarnings, c.Tags, c.Settings}
	if c.ID == 0 {
		return scan(pool.QueryRow(ctx, `INSERT INTO connection (name, implementation, movies, series, triggers, include_health_warnings, tags, settings)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+columns, args...))
	}
	return scan(pool.QueryRow(ctx, `UPDATE connection SET name = $1, implementation = $2, movies = $3, series = $4,
		triggers = $5, include_health_warnings = $6, tags = $7, settings = $8 WHERE id = $9 RETURNING `+columns, append(args, c.ID)...))
}

func Delete(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM connection WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNotFound
	}
	return err
}

// SaveSettings keeps what a provider renewed, such as a token.
func SaveSettings(ctx context.Context, pool *pgxpool.Pool, id int, s Settings) error {
	_, err := pool.Exec(ctx, `UPDATE connection SET settings = $1 WHERE id = $2`, s, id)
	return err
}

// Events are delivered one at a time in the order they happened, away from
// whatever caused them.
var (
	queue     = make(chan delivery, 1000)
	startOnce sync.Once
	pending   sync.WaitGroup
)

type delivery struct {
	pool  *pgxpool.Pool
	event Event
}

// Publish hands an event to every connection which wants it, without waiting.
func Publish(pool *pgxpool.Pool, e Event) {
	if pool == nil {
		return
	}
	startOnce.Do(func() {
		go func() {
			for d := range queue {
				deliver(context.Background(), d.pool, d.event)
				pending.Done()
			}
		}()
	})
	pending.Add(1)
	select {
	case queue <- delivery{pool, e}:
	default:
		pending.Done()
		applog.Warnf("Connect", "too many events are waiting; dropped %s: %s", e.Title, e.Message)
	}
}

// Wait blocks until the events published so far have been delivered.
func Wait() { pending.Wait() }

func deliver(ctx context.Context, pool *pgxpool.Pool, e Event) {
	connections, err := List(ctx, pool)
	if err != nil {
		applog.Warnf("Connect", "listing connections: %v", err)
		return
	}
	connections = slices.DeleteFunc(connections, func(c Connection) bool { return !c.Wants(e) })
	if len(connections) == 0 {
		return
	}
	enrich(&e)
	var wg sync.WaitGroup
	for _, c := range connections {
		wg.Add(1)
		go func(c Connection) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					applog.Errorf("Connect", "%s: recovered from panic: %v", c.Name, r)
				}
			}()
			before := c.Settings.Str("accessToken")
			if err := Send(ctx, c, e); err != nil {
				applog.Warnf("Connect", "%s: unable to send %s: %v", c.Name, e.Trigger, err)
			}
			if c.Settings.Str("accessToken") != before {
				if err := SaveSettings(ctx, pool, c.ID, c.Settings); err != nil {
					applog.Warnf("Connect", "%s: unable to keep the renewed token: %v", c.Name, err)
				}
			}
		}(c)
	}
	wg.Wait()
}
