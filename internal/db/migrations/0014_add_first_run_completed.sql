-- #201: application-wide first-run setup wizard. A single persisted flag on the existing
-- general_settings singleton row -- same pattern as migrations 0010/0012/0013. Per-step
-- completion (is TMDB configured, is at least one media server connected, etc.) is computed
-- live from the data those steps actually depend on, not tracked separately here -- this flag
-- only records "the admin has finished (or explicitly skipped) the wizard itself."
ALTER TABLE general_settings ADD COLUMN first_run_completed BOOLEAN NOT NULL DEFAULT false;
