-- #152 (Login Methods toggles) and #153 (global request quota), both verified against
-- seerr-team/seerr's real SettingsUsers component, commit 62f45d2b (see NOTICE.md). Lives on the
-- existing general_settings singleton row, same reasoning as migration 0010's own comment: one
-- more set of columns, not a new table needing its own CRUD/migration ceremony.
--
-- local_login/plex_login replace what was previously no gate at all (every signed-in-capable
-- account could always try either path) -- defaulting both to true preserves exactly that
-- existing behavior for every current deployment, not a new restriction.
--
-- new_sso_login replaces the CASTRARIUM_SSO_AUTO_CREATE_ACCOUNTS env var (internal/config),
-- default false matching that env var's own existing default -- same reasoning again, no
-- behavior change on upgrade. Unlike upstream's own Plex-only newPlexLogin, this one setting
-- continues to gate auto-create for *both* Plex and Jellyfin SSO, the same shared-flag design
-- internal/auth/plex_login.go's own doc comment already states Castrarium deliberately chose.
--
-- movie_quota_*/tv_quota_* replace CASTRARIUM_REQUEST_QUOTA_{MOVIE,TV}_{LIMIT,DAYS}, defaults
-- matching those env vars' own existing defaults (limit 0 = unlimited, 7-day window).
ALTER TABLE general_settings
	ADD COLUMN local_login BOOLEAN NOT NULL DEFAULT true,
	ADD COLUMN plex_login BOOLEAN NOT NULL DEFAULT true,
	ADD COLUMN new_sso_login BOOLEAN NOT NULL DEFAULT false,
	ADD COLUMN movie_quota_limit INTEGER NOT NULL DEFAULT 0,
	ADD COLUMN movie_quota_days INTEGER NOT NULL DEFAULT 7,
	ADD COLUMN tv_quota_limit INTEGER NOT NULL DEFAULT 0,
	ADD COLUMN tv_quota_days INTEGER NOT NULL DEFAULT 7;
