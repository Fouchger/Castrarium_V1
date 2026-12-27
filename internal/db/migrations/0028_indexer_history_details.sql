-- Prowlarr-style History and Stats need to know where a query came from and
-- what it returned. Searches used to be stored as 'releaseGrabbed'; they are
-- queries, and 'releaseGrabbed' now means a release was actually grabbed.
UPDATE indexer_history SET event_type = 'indexerQuery' WHERE event_type = 'releaseGrabbed';

ALTER TABLE indexer_history
    ADD COLUMN source TEXT NOT NULL DEFAULT '',
    ADD COLUMN host TEXT NOT NULL DEFAULT '',
    ADD COLUMN user_agent TEXT NOT NULL DEFAULT '',
    ADD COLUMN title TEXT NOT NULL DEFAULT '',
    ADD COLUMN results INTEGER NOT NULL DEFAULT 0;
