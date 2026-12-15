// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/entity/Blocklist.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally
// licensed under MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the persisted schema + basic CRUD -- see migration 0009's own comment for
// the field-level drop (blocklistedTags / automated tag-based blocklisting).
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BlocklistEntry is one admin-blocked title.
type BlocklistEntry struct {
	ID          int64     `json:"id"`
	TMDBID      int64     `json:"tmdbId"`
	MediaType   MediaType `json:"mediaType"`
	Title       *string   `json:"title,omitempty"`
	BlockedByID int64     `json:"blockedById"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ErrBlocklistEntryNotFound is returned by BlocklistRepository's lookups when no row matches.
var ErrBlocklistEntryNotFound = errors.New("blocklist entry not found")

// ErrAlreadyBlocklisted is returned by BlocklistRepository.Create for a (tmdbID, mediaType) pair
// that's already blocked.
var ErrAlreadyBlocklisted = errors.New("this title is already blocklisted")

// BlocklistRepository is Castrarium's only access path to the blocklist table.
type BlocklistRepository struct {
	pool *pgxpool.Pool
}

// NewBlocklistRepository builds a BlocklistRepository backed by pool.
func NewBlocklistRepository(pool *pgxpool.Pool) *BlocklistRepository {
	return &BlocklistRepository{pool: pool}
}

// Create blocks tmdbID/mediaType. Returns ErrAlreadyBlocklisted if that pair is already blocked.
func (r *BlocklistRepository) Create(ctx context.Context, tmdbID int64, mediaType MediaType, title *string, blockedByID int64) (*BlocklistEntry, error) {
	const stmt = `
		INSERT INTO blocklist (tmdb_id, media_type, title, blocked_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id, tmdb_id, media_type, title, blocked_by, created_at`

	row := r.pool.QueryRow(ctx, stmt, tmdbID, mediaType, title, blockedByID)
	entry, err := scanBlocklistEntry(row)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, ErrAlreadyBlocklisted
	}
	return entry, err
}

// GetByTMDBID looks up tmdbID/mediaType's blocklist entry. Returns ErrBlocklistEntryNotFound if
// it isn't blocked.
func (r *BlocklistRepository) GetByTMDBID(ctx context.Context, tmdbID int64, mediaType MediaType) (*BlocklistEntry, error) {
	row := r.pool.QueryRow(ctx, `SELECT id, tmdb_id, media_type, title, blocked_by, created_at FROM blocklist WHERE tmdb_id = $1 AND media_type = $2`, tmdbID, mediaType)
	return scanBlocklistEntry(row)
}

// ListAll lists every blocklist entry, most recently blocked first.
func (r *BlocklistRepository) ListAll(ctx context.Context) ([]*BlocklistEntry, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, tmdb_id, media_type, title, blocked_by, created_at FROM blocklist ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("querying blocklist: %w", err)
	}
	defer rows.Close()

	var entries []*BlocklistEntry
	for rows.Next() {
		entry, err := scanBlocklistEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading blocklist: %w", err)
	}
	return entries, nil
}

// Delete unblocks tmdbID/mediaType. Returns ErrBlocklistEntryNotFound if it isn't blocked.
func (r *BlocklistRepository) Delete(ctx context.Context, tmdbID int64, mediaType MediaType) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM blocklist WHERE tmdb_id = $1 AND media_type = $2`, tmdbID, mediaType)
	if err != nil {
		return fmt.Errorf("deleting blocklist entry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrBlocklistEntryNotFound
	}
	return nil
}

func scanBlocklistEntry(row pgx.Row) (*BlocklistEntry, error) {
	var e BlocklistEntry
	err := row.Scan(&e.ID, &e.TMDBID, &e.MediaType, &e.Title, &e.BlockedByID, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrBlocklistEntryNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning blocklist entry row: %w", err)
	}
	return &e, nil
}
