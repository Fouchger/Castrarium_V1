-- Library Import (#452), following Radarr: remember which folder a title
-- was imported from, so it stops showing as an unmapped folder, and keep
-- the Minimum Availability chosen for it.
ALTER TABLE movie_library ADD COLUMN folder_path TEXT;
ALTER TABLE movie_library ADD COLUMN minimum_availability TEXT NOT NULL DEFAULT 'released'
    CHECK (minimum_availability IN ('announced', 'inCinemas', 'released'));
