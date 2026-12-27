-- Cross-seed engine (#389): one row per match attempt (hit or miss) against
-- another configured indexer for a release this app already has, so a
-- future Settings > Grabber > Cross-seed tab can show match history.
CREATE TABLE cross_seed_matches (
    id SERIAL PRIMARY KEY,
    source_torrent_hash TEXT NOT NULL,
    matched_indexer_id INTEGER REFERENCES indexers(id) ON DELETE SET NULL,
    matched_torrent_hash TEXT,
    status TEXT NOT NULL, -- grabbed | no_match | rejected
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX cross_seed_matches_source_hash_idx ON cross_seed_matches (source_torrent_hash);
