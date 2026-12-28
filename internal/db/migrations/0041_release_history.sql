-- What History's details need beyond the columns every event has (indexer
-- flags, info URL, languages and so on), as Radarr keeps in History.Data.
ALTER TABLE download_history ADD COLUMN data JSONB NOT NULL DEFAULT '{}';

-- Radarr's Blocklist: releases of one movie that are never grabbed again.
-- (The blocklist table is Seerr's, and blocks whole titles.)
CREATE TABLE release_blocklist (
    id SERIAL PRIMARY KEY,
    movie_id INTEGER NOT NULL REFERENCES movie_library(id) ON DELETE CASCADE,
    source_title TEXT NOT NULL,
    torrent_hash TEXT NOT NULL DEFAULT '',
    indexer_name TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX release_blocklist_movie_id_idx ON release_blocklist(movie_id);
