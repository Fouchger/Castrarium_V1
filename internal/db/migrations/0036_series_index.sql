-- What Sonarr's Series index shows, sorts and filters on (issue #474).
ALTER TABLE series_library ADD COLUMN status TEXT NOT NULL DEFAULT 'continuing'
    CHECK (status IN ('continuing', 'ended', 'upcoming', 'deleted'));
ALTER TABLE series_library ADD COLUMN network TEXT NOT NULL DEFAULT '';
ALTER TABLE series_library ADD COLUMN genres TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE series_library ADD COLUMN certification TEXT NOT NULL DEFAULT '';
ALTER TABLE series_library ADD COLUMN original_language TEXT NOT NULL DEFAULT '';
ALTER TABLE series_library ADD COLUMN original_country TEXT NOT NULL DEFAULT '';
ALTER TABLE series_library ADD COLUMN rating DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE series_library ADD COLUMN monitor_new_items TEXT NOT NULL DEFAULT 'all'
    CHECK (monitor_new_items IN ('all', 'none'));
ALTER TABLE series_library ADD COLUMN metadata_refreshed_at TIMESTAMPTZ;

ALTER TABLE episode ADD COLUMN file_size BIGINT NOT NULL DEFAULT 0;

CREATE TABLE tag (
    id SERIAL PRIMARY KEY,
    label TEXT NOT NULL UNIQUE
);

CREATE TABLE series_tag (
    series_id INTEGER NOT NULL REFERENCES series_library(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
    PRIMARY KEY (series_id, tag_id)
);
