package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// generateAPIKey returns a random 32-character hex string, the same shape
// Torznab/Newznab clients (and this project's own Prowlarr-style Indexers
// page) expect an API key to look like.
func generateAPIKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating API key: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// EnsureGrabberTorznabAPIKey returns the Grabber module's Torznab-server
// endpoint's API key (#388), generating and persisting one on first call.
// Lives in this package (not internal/grabber or internal/httpapi, both of
// which call it) so cmd/server's Settings > Grabber tab and cmd/grabber's
// own Torznab handler — two different processes, and two packages that
// otherwise don't import each other — always agree on the same key with
// no separate sync step.
func EnsureGrabberTorznabAPIKey(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	var key string
	err := pool.QueryRow(ctx, `SELECT torznab_api_key FROM grabber_settings WHERE id = 1`).Scan(&key)
	if err == nil {
		return key, nil
	}

	newKey, genErr := generateAPIKey()
	if genErr != nil {
		return "", genErr
	}
	// ON CONFLICT DO NOTHING + a re-read handles the race between this
	// read-then-write and a concurrent caller doing the same thing (e.g.
	// cmd/server's Settings > Grabber tab and cmd/grabber both starting at
	// once): whichever insert wins, both end up returning the same key.
	if _, err := pool.Exec(ctx,
		`INSERT INTO grabber_settings (id, torznab_api_key) VALUES (1, $1) ON CONFLICT (id) DO NOTHING`,
		newKey,
	); err != nil {
		return "", fmt.Errorf("saving Torznab API key: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT torznab_api_key FROM grabber_settings WHERE id = 1`).Scan(&key); err != nil {
		return "", fmt.Errorf("reading Torznab API key: %w", err)
	}
	return key, nil
}
