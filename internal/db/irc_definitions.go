package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// IrcDefinition is one row of irc_definitions: one tracker's announce
// channel connection details, for the IRC instant-grab engine (#391).
type IrcDefinition struct {
	ID              int    `json:"id"`
	IndexerID       *int   `json:"indexerId,omitempty"`
	Name            string `json:"name"`
	Server          string `json:"server"`
	Port            int    `json:"port"`
	TLS             bool   `json:"tls"`
	Channel         string `json:"channel"`
	Nick            string `json:"nick"`
	InviteCommand   string `json:"inviteCommand,omitempty"`
	AnnouncePattern string `json:"announcePattern"`
	Enabled         bool   `json:"enabled"`
}

// IrcFilter is one row of irc_filters: a match rule tied to one
// IrcDefinition, deciding what an announce on its channel grabs into.
type IrcFilter struct {
	ID              int    `json:"id"`
	IrcDefinitionID int    `json:"ircDefinitionId"`
	Name            string `json:"name"`
	MatchPattern    string `json:"matchPattern,omitempty"`
	MinSizeBytes    *int64 `json:"minSizeBytes,omitempty"`
	MaxSizeBytes    *int64 `json:"maxSizeBytes,omitempty"`
	Category        string `json:"category"`
	Enabled         bool   `json:"enabled"`
}

// ListIrcDefinitions returns every configured IRC tracker.
func ListIrcDefinitions(ctx context.Context, pool *pgxpool.Pool) ([]IrcDefinition, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, indexer_id, name, server, port, tls, channel, nick, invite_command, announce_pattern, enabled
		 FROM irc_definitions ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var defs []IrcDefinition
	for rows.Next() {
		var d IrcDefinition
		var invite *string
		if err := rows.Scan(&d.ID, &d.IndexerID, &d.Name, &d.Server, &d.Port, &d.TLS, &d.Channel, &d.Nick, &invite, &d.AnnouncePattern, &d.Enabled); err != nil {
			return nil, err
		}
		if invite != nil {
			d.InviteCommand = *invite
		}
		defs = append(defs, d)
	}
	return defs, rows.Err()
}

// CreateIrcDefinition inserts a new IRC tracker definition.
func CreateIrcDefinition(ctx context.Context, pool *pgxpool.Pool, d IrcDefinition) (int, error) {
	var id int
	err := pool.QueryRow(ctx,
		`INSERT INTO irc_definitions (indexer_id, name, server, port, tls, channel, nick, invite_command, announce_pattern, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10) RETURNING id`,
		d.IndexerID, d.Name, d.Server, d.Port, d.TLS, d.Channel, d.Nick, d.InviteCommand, d.AnnouncePattern, d.Enabled,
	).Scan(&id)
	return id, err
}

// DeleteIrcDefinition removes an IRC tracker definition and its filters
// (cascade).
func DeleteIrcDefinition(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM irc_definitions WHERE id = $1`, id)
	return err
}

// ListIrcFilters returns every filter for definitionID.
func ListIrcFilters(ctx context.Context, pool *pgxpool.Pool, definitionID int) ([]IrcFilter, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, irc_definition_id, name, COALESCE(match_pattern, ''), min_size_bytes, max_size_bytes, category, enabled
		 FROM irc_filters WHERE irc_definition_id = $1 ORDER BY name`,
		definitionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var filters []IrcFilter
	for rows.Next() {
		var f IrcFilter
		if err := rows.Scan(&f.ID, &f.IrcDefinitionID, &f.Name, &f.MatchPattern, &f.MinSizeBytes, &f.MaxSizeBytes, &f.Category, &f.Enabled); err != nil {
			return nil, err
		}
		filters = append(filters, f)
	}
	return filters, rows.Err()
}

// ListAllEnabledIrcFilters returns every enabled filter across every
// definition, keyed by definition id, for the IRC engine's startup.
func ListAllEnabledIrcFilters(ctx context.Context, pool *pgxpool.Pool) (map[int][]IrcFilter, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, irc_definition_id, name, COALESCE(match_pattern, ''), min_size_bytes, max_size_bytes, category, enabled
		 FROM irc_filters WHERE enabled = true`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byDefinition := make(map[int][]IrcFilter)
	for rows.Next() {
		var f IrcFilter
		if err := rows.Scan(&f.ID, &f.IrcDefinitionID, &f.Name, &f.MatchPattern, &f.MinSizeBytes, &f.MaxSizeBytes, &f.Category, &f.Enabled); err != nil {
			return nil, err
		}
		byDefinition[f.IrcDefinitionID] = append(byDefinition[f.IrcDefinitionID], f)
	}
	return byDefinition, rows.Err()
}

// CreateIrcFilter inserts a new filter under f.IrcDefinitionID.
func CreateIrcFilter(ctx context.Context, pool *pgxpool.Pool, f IrcFilter) (int, error) {
	var id int
	err := pool.QueryRow(ctx,
		`INSERT INTO irc_filters (irc_definition_id, name, match_pattern, min_size_bytes, max_size_bytes, category, enabled)
		 VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7) RETURNING id`,
		f.IrcDefinitionID, f.Name, f.MatchPattern, f.MinSizeBytes, f.MaxSizeBytes, f.Category, f.Enabled,
	).Scan(&id)
	return id, err
}

// DeleteIrcFilter removes one filter.
func DeleteIrcFilter(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `DELETE FROM irc_filters WHERE id = $1`, id)
	return err
}

// GetIndexerByID returns indexer id, the counterpart to GetIndexerByName
// used elsewhere -- the IRC engine resolves an IrcDefinition's IndexerID
// to the indexer row it grabs through (Cardigann login/session included).
func GetIndexerByID(ctx context.Context, pool *pgxpool.Pool, id int) (Indexer, error) {
	var ix Indexer
	err := pool.QueryRow(ctx,
		`SELECT id, name, enabled, protocol, implementation, base_url, api_path, api_key, categories, priority, tags, settings, created_at, updated_at
		 FROM indexers WHERE id = $1`,
		id,
	).Scan(&ix.ID, &ix.Name, &ix.Enabled, &ix.Protocol, &ix.Implementation, &ix.BaseURL, &ix.APIPath, &ix.APIKey, &ix.Categories, &ix.Priority, &ix.Tags, &ix.Settings, &ix.CreatedAt, &ix.UpdatedAt)
	return ix, err
}
