-- What Sonarr's series page shows per episode (issue #475).
ALTER TABLE episode ADD COLUMN overview TEXT NOT NULL DEFAULT '';
ALTER TABLE episode ADD COLUMN file_path TEXT NOT NULL DEFAULT '';
