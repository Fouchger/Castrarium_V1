-- Monitored TMDB collections (#456), Radarr's MovieCollection: every
-- released movie of a monitored collection is added to the library with
-- these options. 0034 belongs to the series Library Import (#454).
CREATE TABLE movie_collection (
    tmdb_id INTEGER PRIMARY KEY,
    monitored BOOLEAN NOT NULL DEFAULT true,
    quality_profile_id INTEGER NOT NULL REFERENCES quality_profile(id),
    root_folder TEXT NOT NULL,
    minimum_availability TEXT NOT NULL DEFAULT 'released'
        CHECK (minimum_availability IN ('announced', 'inCinemas', 'released'))
);
