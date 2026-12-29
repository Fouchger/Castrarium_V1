-- TVDB numbering for series (#629, docs/design/decision-engine.md section 5).
-- absolute_number counts across seasons; tvdb_id says which TVDB episode a row
-- is. Both are 0 until the series is renumbered.
ALTER TABLE episode ADD COLUMN absolute_number INTEGER NOT NULL DEFAULT 0;
ALTER TABLE episode ADD COLUMN tvdb_id INTEGER NOT NULL DEFAULT 0;
