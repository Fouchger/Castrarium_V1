-- Radarr's MovieFiles: what is recorded about each of a movie's video files.
CREATE TABLE movie_file (
    id SERIAL PRIMARY KEY,
    movie_id INTEGER NOT NULL REFERENCES movie_library(id) ON DELETE CASCADE,
    -- Inside the movie's folder, with forward slashes.
    relative_path TEXT NOT NULL,
    size BIGINT NOT NULL DEFAULT 0,
    date_added TIMESTAMPTZ NOT NULL DEFAULT now(),
    quality TEXT NOT NULL DEFAULT 'Unknown',
    proper BOOLEAN NOT NULL DEFAULT false,
    real BOOLEAN NOT NULL DEFAULT false,
    languages INTEGER[] NOT NULL DEFAULT '{0}',
    release_group TEXT NOT NULL DEFAULT '',
    edition TEXT NOT NULL DEFAULT '',
    indexer_flags INTEGER NOT NULL DEFAULT 0,
    -- ffprobe's answer, NULL until it can read the file.
    media_info JSONB,
    UNIQUE (movie_id, relative_path)
);
