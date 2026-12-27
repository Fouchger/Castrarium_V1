-- Series Library Import (#454), following Sonarr: remember which folder a
-- series lives in, so it stops showing as an unmapped folder and can be
-- rescanned, and keep the options chosen for it.
ALTER TABLE series_library ADD COLUMN folder_path TEXT;
ALTER TABLE series_library ADD COLUMN series_type TEXT NOT NULL DEFAULT 'standard'
    CHECK (series_type IN ('standard', 'daily', 'anime'));
ALTER TABLE series_library ADD COLUMN season_folder BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE series_library ADD COLUMN metadata_language TEXT NOT NULL DEFAULT 'en';
