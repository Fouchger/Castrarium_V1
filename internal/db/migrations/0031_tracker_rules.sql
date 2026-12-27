-- Share-limit / cleanup engine (#390): per-tracker ratio/seeding-time rules
-- beyond what qBittorrent's own per-category limits (categories.json) can
-- do alone -- keyed by indexer, not category, and aware of cross-seed's
-- own match records before ever removing data.
CREATE TABLE tracker_rules (
    id SERIAL PRIMARY KEY,
    indexer_id INTEGER NOT NULL UNIQUE REFERENCES indexers(id) ON DELETE CASCADE,
    ratio_limit REAL,
    seeding_time_limit_minutes INTEGER,
    share_limit_action TEXT NOT NULL DEFAULT 'pause' -- pause | remove
);
