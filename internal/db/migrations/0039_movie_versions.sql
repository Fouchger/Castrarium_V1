-- A movie may be kept more than once, as "(Version 2)" and so on, chosen
-- from Library Import's duplicate comparison.
ALTER TABLE movie_library ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE movie_library DROP CONSTRAINT movie_library_tmdb_id_key;
ALTER TABLE movie_library ADD CONSTRAINT movie_library_tmdb_id_version_key UNIQUE (tmdb_id, version);
