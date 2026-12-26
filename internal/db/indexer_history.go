package db

import (
	"context"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/redact"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IndexerHistoryEntry mirrors the indexer_history table, one row per query or
// grab, the Go equivalent of a Prowlarr History row.
type IndexerHistoryEntry struct {
	ID           int       `json:"id"`
	IndexerID    int       `json:"indexerId"`
	IndexerName  string    `json:"indexerName"`
	EventType    string    `json:"eventType"`
	Query        string    `json:"query,omitempty"`
	Categories   []int     `json:"categories"`
	Success      bool      `json:"success"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
	ElapsedMs    int       `json:"elapsedMs"`
	Source       string    `json:"source,omitempty"`
	Host         string    `json:"host,omitempty"`
	UserAgent    string    `json:"userAgent,omitempty"`
	Title        string    `json:"title,omitempty"`
	Results      int       `json:"results"`
	CreatedAt    time.Time `json:"createdAt"`
}

// RecordIndexerHistory inserts a history row.
func RecordIndexerHistory(ctx context.Context, pool *pgxpool.Pool, e IndexerHistoryEntry) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO indexer_history (indexer_id, event_type, query, categories, success, error_message,
			elapsed_ms, source, host, user_agent, title, results)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, NULLIF($6, ''), $7, $8, $9, $10, $11, $12)
	`, e.IndexerID, e.EventType, e.Query, intsToCSV(e.Categories), e.Success, redact.String(e.ErrorMessage),
		e.ElapsedMs, e.Source, e.Host, e.UserAgent, e.Title, e.Results)
	return err
}

// IndexerHistoryFilter narrows ListIndexerHistory; zero values match all.
type IndexerHistoryFilter struct {
	IndexerID int
	EventType string
	Success   *bool
	Ascending bool
}

const indexerHistoryColumns = `h.id, h.indexer_id, i.name, h.event_type, COALESCE(h.query, ''), h.categories,
	h.success, COALESCE(h.error_message, ''), h.elapsed_ms, h.source, h.host, h.user_agent, h.title,
	h.results, h.created_at`

const indexerHistoryWhere = ` WHERE ($1 = 0 OR h.indexer_id = $1) AND ($2 = '' OR h.event_type = $2)
	AND ($3::boolean IS NULL OR h.success = $3)`

// ListIndexerHistory returns one page of history rows, newest first unless
// f.Ascending, and the number of rows matching f.
func ListIndexerHistory(ctx context.Context, pool *pgxpool.Pool, f IndexerHistoryFilter, skip, take int) ([]IndexerHistoryEntry, int, error) {
	args := []any{f.IndexerID, f.EventType, f.Success}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM indexer_history h`+indexerHistoryWhere, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	direction := "DESC"
	if f.Ascending {
		direction = "ASC"
	}
	rows, err := pool.Query(ctx, `SELECT `+indexerHistoryColumns+`
		FROM indexer_history h JOIN indexers i ON i.id = h.indexer_id`+indexerHistoryWhere+`
		ORDER BY h.created_at `+direction+`, h.id `+direction+`
		LIMIT `+strconv.Itoa(take)+` OFFSET `+strconv.Itoa(max(skip, 0)), args...)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, scanIndexerHistory)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func scanIndexerHistory(row pgx.CollectableRow) (IndexerHistoryEntry, error) {
	var e IndexerHistoryEntry
	var categoriesCSV string
	err := row.Scan(&e.ID, &e.IndexerID, &e.IndexerName, &e.EventType, &e.Query, &categoriesCSV,
		&e.Success, &e.ErrorMessage, &e.ElapsedMs, &e.Source, &e.Host, &e.UserAgent, &e.Title,
		&e.Results, &e.CreatedAt)
	e.Categories = csvToInts(categoriesCSV)
	// Rows recorded before redaction was added may still hold URLs.
	e.ErrorMessage = redact.String(e.ErrorMessage)
	return e, err
}

// ClearIndexerHistory deletes every history row.
func ClearIndexerHistory(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `DELETE FROM indexer_history`)
	return err
}

// IndexerFailure describes an indexer whose latest attempts have all failed.
type IndexerFailure struct {
	InitialFailure    time.Time `json:"initialFailure"`
	MostRecentFailure time.Time `json:"mostRecentFailure"`
	Message           string    `json:"message"`
}

// IndexerFailures returns, by indexer id, the run of failed queries since each
// indexer's last successful one.
func IndexerFailures(ctx context.Context, pool *pgxpool.Pool) (map[int]IndexerFailure, error) {
	rows, err := pool.Query(ctx, `
		SELECT h.indexer_id, min(h.created_at), max(h.created_at),
			(array_agg(COALESCE(h.error_message, '') ORDER BY h.created_at DESC))[1]
		FROM indexer_history h
		WHERE h.event_type = 'indexerQuery' AND NOT h.success AND h.created_at > COALESCE((
			SELECT max(s.created_at) FROM indexer_history s
			WHERE s.indexer_id = h.indexer_id AND s.event_type = 'indexerQuery' AND s.success), '-infinity')
		GROUP BY h.indexer_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]IndexerFailure{}
	for rows.Next() {
		var id int
		var f IndexerFailure
		if err := rows.Scan(&id, &f.InitialFailure, &f.MostRecentFailure, &f.Message); err != nil {
			return nil, err
		}
		f.Message = redact.String(f.Message)
		out[id] = f
	}
	return out, rows.Err()
}

// IndexerStat is one indexer's totals for the Stats page.
type IndexerStat struct {
	IndexerID               int    `json:"indexerId"`
	IndexerName             string `json:"indexerName"`
	NumberOfQueries         int    `json:"numberOfQueries"`
	NumberOfGrabs           int    `json:"numberOfGrabs"`
	NumberOfFailedQueries   int    `json:"numberOfFailedQueries"`
	NumberOfFailedGrabs     int    `json:"numberOfFailedGrabs"`
	NumberOfSearchQueries   int    `json:"numberOfSearchQueries"`
	NumberOfFeedQueries     int    `json:"numberOfFeedQueries"`
	NumberOfTestQueries     int    `json:"numberOfTestQueries"`
	AverageResponseTime     int    `json:"averageResponseTime"`
	AverageGrabResponseTime int    `json:"averageGrabResponseTime"`
}

// NamedCount is a query/grab count for one host or user agent.
type NamedCount struct {
	Name    string `json:"name"`
	Queries int    `json:"queries"`
	Grabs   int    `json:"grabs"`
}

const indexerStatsWhere = ` WHERE h.created_at >= $1 AND h.created_at < $2
	AND (cardinality($3::int[]) = 0 OR h.indexer_id = ANY($3))`

// IndexerStats totals history between from and to, for indexerIDs (all when
// empty).
func IndexerStats(ctx context.Context, pool *pgxpool.Pool, from, to time.Time, indexerIDs []int) ([]IndexerStat, error) {
	if indexerIDs == nil {
		indexerIDs = []int{}
	}
	rows, err := pool.Query(ctx, `
		SELECT h.indexer_id, i.name,
			count(*) FILTER (WHERE h.event_type = 'indexerQuery'),
			count(*) FILTER (WHERE h.event_type = 'releaseGrabbed'),
			count(*) FILTER (WHERE h.event_type = 'indexerQuery' AND NOT h.success),
			count(*) FILTER (WHERE h.event_type = 'releaseGrabbed' AND NOT h.success),
			count(*) FILTER (WHERE h.event_type = 'indexerQuery' AND h.source NOT IN ('Feed', 'Test')),
			count(*) FILTER (WHERE h.event_type = 'indexerQuery' AND h.source = 'Feed'),
			count(*) FILTER (WHERE h.event_type = 'indexerQuery' AND h.source = 'Test'),
			COALESCE(avg(h.elapsed_ms) FILTER (WHERE h.event_type = 'indexerQuery'), 0)::int,
			COALESCE(avg(h.elapsed_ms) FILTER (WHERE h.event_type = 'releaseGrabbed'), 0)::int
		FROM indexer_history h JOIN indexers i ON i.id = h.indexer_id`+indexerStatsWhere+`
		GROUP BY h.indexer_id, i.name ORDER BY i.name`, from, to, indexerIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IndexerStat])
}

// IndexerStatsBy totals the same rows by "host" or "user_agent", for requests
// that came in through a feed (the only ones with a caller to name).
func IndexerStatsBy(ctx context.Context, pool *pgxpool.Pool, column string, from, to time.Time, indexerIDs []int) ([]NamedCount, error) {
	if column != "host" && column != "user_agent" {
		column = "host"
	}
	if indexerIDs == nil {
		indexerIDs = []int{}
	}
	rows, err := pool.Query(ctx, `
		SELECT h.`+column+`,
			count(*) FILTER (WHERE h.event_type = 'indexerQuery'),
			count(*) FILTER (WHERE h.event_type = 'releaseGrabbed')
		FROM indexer_history h`+indexerStatsWhere+` AND h.`+column+` <> ''
		GROUP BY h.`+column+` ORDER BY 2 DESC, 1`, from, to, indexerIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[NamedCount])
}
