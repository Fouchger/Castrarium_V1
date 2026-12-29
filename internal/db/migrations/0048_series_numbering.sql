-- Which source numbers a series' episodes (#629): 'tmdb', or 'tvdb' once it
-- has been renumbered. A refresh reads the same one.
ALTER TABLE series_library ADD COLUMN numbering TEXT NOT NULL DEFAULT 'tmdb';
