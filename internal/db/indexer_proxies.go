package db

import (
	"context"
	"fmt"
	"time"

	"github.com/Fouchger/Castrarium/internal/indexerproxy"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IndexerProxy mirrors the indexer_proxies table: a named proxy (Prowlarr's
// Settings > Indexers > Proxies) that an indexer opts into by sharing a
// tag with it, for an indexer whose Cloudflare IP-reputation score blocks
// every datacenter egress IP regardless of browser stealth (#211).
type IndexerProxy struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Username  string    `json:"username,omitempty"`
	Password  string    `json:"password,omitempty"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func scanIndexerProxy(row pgx.Row) (IndexerProxy, error) {
	var p IndexerProxy
	var tagsCSV string
	if err := row.Scan(&p.ID, &p.Name, &p.Type, &p.Host, &p.Port, &p.Username, &p.Password,
		&tagsCSV, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return IndexerProxy{}, err
	}
	p.Tags = csvToStrings(tagsCSV)
	return p, nil
}

const indexerProxyColumns = `id, name, type, host, port, username, password, tags, created_at, updated_at`

// ListIndexerProxies returns every configured proxy, by name.
func ListIndexerProxies(ctx context.Context, pool *pgxpool.Pool) ([]IndexerProxy, error) {
	rows, err := pool.Query(ctx, `SELECT `+indexerProxyColumns+` FROM indexer_proxies ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []IndexerProxy
	for rows.Next() {
		p, err := scanIndexerProxy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetIndexerProxy returns a single proxy by ID, or ErrNotFound.
func GetIndexerProxy(ctx context.Context, pool *pgxpool.Pool, id int) (IndexerProxy, error) {
	row := pool.QueryRow(ctx, `SELECT `+indexerProxyColumns+` FROM indexer_proxies WHERE id = $1`, id)
	p, err := scanIndexerProxy(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return IndexerProxy{}, ErrNotFound
		}
		return IndexerProxy{}, err
	}
	return p, nil
}

// CreateIndexerProxy inserts a new proxy.
func CreateIndexerProxy(ctx context.Context, pool *pgxpool.Pool, p IndexerProxy) (IndexerProxy, error) {
	row := pool.QueryRow(ctx, `
		INSERT INTO indexer_proxies (name, type, host, port, username, password, tags)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+indexerProxyColumns,
		p.Name, p.Type, p.Host, p.Port, p.Username, p.Password, stringsToCSV(p.Tags),
	)
	return scanIndexerProxy(row)
}

// UpdateIndexerProxy replaces an existing proxy's editable fields.
func UpdateIndexerProxy(ctx context.Context, pool *pgxpool.Pool, id int, p IndexerProxy) (IndexerProxy, error) {
	row := pool.QueryRow(ctx, `
		UPDATE indexer_proxies SET
			name = $2, type = $3, host = $4, port = $5, username = $6, password = $7, tags = $8, updated_at = now()
		WHERE id = $1
		RETURNING `+indexerProxyColumns,
		id, p.Name, p.Type, p.Host, p.Port, p.Username, p.Password, stringsToCSV(p.Tags),
	)
	p, err := scanIndexerProxy(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return IndexerProxy{}, ErrNotFound
		}
		return IndexerProxy{}, err
	}
	return p, nil
}

// DeleteIndexerProxy removes a proxy definition. Any indexer whose only
// shared tag was with this proxy simply goes back to a direct connection
// -- there's no foreign key tying an indexer to a specific proxy row, the
// same loose tag-intersection coupling Prowlarr itself uses.
func DeleteIndexerProxy(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM indexer_proxies WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ProxyForIndexer returns the first configured proxy that shares a tag
// with ix, or (IndexerProxy{}, false) if ix has none configured --
// Prowlarr's own `Tags.Intersect(proxy.Definition.Tags).Any()`, simplified
// to "first match" since Prowlarr itself also only ever applies one
// non-FlareSolverr proxy per indexer.
func ProxyForIndexer(ctx context.Context, pool *pgxpool.Pool, ix Indexer) (IndexerProxy, bool, error) {
	if len(ix.Tags) == 0 {
		return IndexerProxy{}, false, nil
	}
	proxies, err := ListIndexerProxies(ctx, pool)
	if err != nil {
		return IndexerProxy{}, false, err
	}
	ixTags := make(map[string]bool, len(ix.Tags))
	for _, t := range ix.Tags {
		ixTags[t] = true
	}
	for _, p := range proxies {
		for _, t := range p.Tags {
			if ixTags[t] {
				return p, true, nil
			}
		}
	}
	return IndexerProxy{}, false, nil
}

// ResolveIndexerProxyConfig is ProxyForIndexer's result converted to the
// indexerproxy.Config shape the cardigann/indexers/cfsolver packages
// take, so every search/test/grab call site across packages shares one
// lookup+conversion instead of repeating it.
func ResolveIndexerProxyConfig(ctx context.Context, pool *pgxpool.Pool, ix Indexer) (*indexerproxy.Config, error) {
	p, ok, err := ProxyForIndexer(ctx, pool, ix)
	if err != nil {
		return nil, fmt.Errorf("looking up indexer proxy: %w", err)
	}
	if !ok {
		return nil, nil
	}
	return &indexerproxy.Config{
		Type:     indexerproxy.Type(p.Type),
		Host:     p.Host,
		Port:     p.Port,
		Username: p.Username,
		Password: p.Password,
	}, nil
}
