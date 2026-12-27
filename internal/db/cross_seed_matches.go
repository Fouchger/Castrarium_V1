package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Cross-seed match status values (#389).
const (
	CrossSeedStatusGrabbed  = "grabbed"
	CrossSeedStatusNoMatch  = "no_match"
	CrossSeedStatusRejected = "rejected"
)

// CrossSeedMatch is one row of cross_seed_matches: one match attempt
// (hit or miss) of a torrent Castrarium already has against another
// configured indexer.
type CrossSeedMatch struct {
	ID                int    `json:"id"`
	SourceTorrentHash string `json:"sourceTorrentHash"`
	MatchedIndexerID  *int   `json:"matchedIndexerId,omitempty"`
	// MatchedTorrentHash is the matched release's own GUID from the
	// indexer that served it, recorded as an identifying reference for
	// Settings > Grabber > Cross-seed's history -- not guaranteed to be
	// the literal BitTorrent info hash qbittorrent assigns once added.
	MatchedTorrentHash *string   `json:"matchedTorrentHash,omitempty"`
	Status             string    `json:"status"`
	CreatedAt          time.Time `json:"createdAt"`
}

// RecordCrossSeedMatch logs one cross-seed attempt against sourceHash,
// hit or miss, so a future attempt against the same (source, indexer)
// pair can be skipped (see HasCrossSeedAttempt) and so Settings > Grabber
// > Cross-seed has a history to show.
func RecordCrossSeedMatch(ctx context.Context, pool *pgxpool.Pool, sourceHash string, matchedIndexerID *int, matchedHash *string, status string) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO cross_seed_matches (source_torrent_hash, matched_indexer_id, matched_torrent_hash, status)
		 VALUES ($1, $2, $3, $4)`,
		sourceHash, matchedIndexerID, matchedHash, status,
	)
	return err
}

// HasCrossSeedAttempt reports whether sourceHash has already been checked
// against indexerID, win or lose — the cross-seed engine's periodic scan
// (#389) uses this to never re-query the same indexer for the same
// release twice.
func HasCrossSeedAttempt(ctx context.Context, pool *pgxpool.Pool, sourceHash string, indexerID int) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM cross_seed_matches WHERE source_torrent_hash = $1 AND matched_indexer_id = $2)`,
		sourceHash, indexerID,
	).Scan(&exists)
	return exists, err
}

// HasGrabbedCrossSeed reports whether sourceHash has at least one grabbed
// cross-seed match -- the share-limit engine's (#390) signal that this
// torrent's data is also relied on by a torrent cross-seeded onto another
// tracker, so removing its files here would break seeding there too.
func HasGrabbedCrossSeed(ctx context.Context, pool *pgxpool.Pool, sourceHash string) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM cross_seed_matches WHERE source_torrent_hash = $1 AND status = $2)`,
		sourceHash, CrossSeedStatusGrabbed,
	).Scan(&exists)
	return exists, err
}

// ListCrossSeedMatches returns the most recent cross-seed attempts, newest
// first, for Settings > Grabber > Cross-seed's match history.
func ListCrossSeedMatches(ctx context.Context, pool *pgxpool.Pool, limit int) ([]CrossSeedMatch, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, source_torrent_hash, matched_indexer_id, matched_torrent_hash, status, created_at
		 FROM cross_seed_matches ORDER BY created_at DESC LIMIT $1`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var matches []CrossSeedMatch
	for rows.Next() {
		var m CrossSeedMatch
		if err := rows.Scan(&m.ID, &m.SourceTorrentHash, &m.MatchedIndexerID, &m.MatchedTorrentHash, &m.Status, &m.CreatedAt); err != nil {
			return nil, err
		}
		matches = append(matches, m)
	}
	return matches, rows.Err()
}
