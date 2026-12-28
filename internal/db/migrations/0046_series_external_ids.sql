-- A series' ids at TVDB and IMDb (#636), used by naming and, later, by search and TVDB numbering (#629).
ALTER TABLE series_library ADD COLUMN tvdb_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE series_library ADD COLUMN imdb_id TEXT NOT NULL DEFAULT '';

-- Read every series again at the next start, which fills the new columns.
UPDATE series_library SET metadata_refreshed_at = NULL;
