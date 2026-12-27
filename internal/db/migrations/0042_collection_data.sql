-- Radarr's stored collections (#501): each collection's details and movies,
-- so the Collections page is served without calling TMDB.
ALTER TABLE movie_collection ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_collection ADD COLUMN overview TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_collection ADD COLUMN poster_path TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_collection ADD COLUMN backdrop_path TEXT NOT NULL DEFAULT '';
ALTER TABLE movie_collection ADD COLUMN search_on_add BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE movie_collection ADD COLUMN last_info_sync TIMESTAMPTZ;
ALTER TABLE movie_collection ADD COLUMN added_at TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE TABLE collection_movie (
    collection_tmdb_id INTEGER NOT NULL REFERENCES movie_collection(tmdb_id) ON DELETE CASCADE,
    tmdb_id INTEGER NOT NULL,
    title TEXT NOT NULL,
    year INTEGER NOT NULL DEFAULT 0,
    overview TEXT NOT NULL DEFAULT '',
    poster_path TEXT NOT NULL DEFAULT '',
    in_cinemas TEXT NOT NULL DEFAULT '',
    digital_release TEXT NOT NULL DEFAULT '',
    physical_release TEXT NOT NULL DEFAULT '',
    runtime INTEGER NOT NULL DEFAULT 0,
    genres TEXT[] NOT NULL DEFAULT '{}',
    certification TEXT NOT NULL DEFAULT '',
    imdb_id TEXT NOT NULL DEFAULT '',
    youtube_trailer_id TEXT NOT NULL DEFAULT '',
    tmdb_rating DOUBLE PRECISION NOT NULL DEFAULT 0,
    tmdb_votes INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (collection_tmdb_id, tmdb_id)
);

CREATE TABLE collection_tag (
    collection_tmdb_id INTEGER NOT NULL REFERENCES movie_collection(tmdb_id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
    PRIMARY KEY (collection_tmdb_id, tag_id)
);
