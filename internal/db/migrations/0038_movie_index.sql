-- What Radarr's Movie index shows, sorts and filters on (issue #477).
-- Release dates are TMDB's, 'YYYY-MM-DD' or '' when unknown.
ALTER TABLE movie_library ADD COLUMN original_title TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN overview TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN studio TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN genres TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE movie_library ADD COLUMN keywords TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE movie_library ADD COLUMN certification TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN original_language TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN runtime INTEGER NOT NULL DEFAULT 0;
ALTER TABLE movie_library ADD COLUMN popularity DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE movie_library ADD COLUMN tmdb_rating DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE movie_library ADD COLUMN tmdb_votes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE movie_library ADD COLUMN in_cinemas TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN digital_release TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN physical_release TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN imdb_id TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN youtube_trailer_id TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN collection_tmdb_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE movie_library ADD COLUMN collection_title TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_library ADD COLUMN file_size BIGINT NOT NULL DEFAULT 0;
ALTER TABLE movie_library ADD COLUMN metadata_refreshed_at TIMESTAMPTZ;

-- The tag table is shared with series (0036).
CREATE TABLE movie_tag (
    movie_id INTEGER NOT NULL REFERENCES movie_library(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
    PRIMARY KEY (movie_id, tag_id)
);

-- Radarr's list exclusions: monitored collections never add these again.
CREATE TABLE import_exclusion (
    tmdb_id INTEGER PRIMARY KEY,
    title TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
