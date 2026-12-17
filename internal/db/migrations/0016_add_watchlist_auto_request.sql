-- #154 (Auto-Request via Plex Watchlist), verified against seerr-team/seerr's real
-- server/lib/watchlistsync.ts and server/entity/UserSettings.ts, commit 66153957 (see
-- NOTICE.md).
--
-- media_requests.is_auto_request/ignore_quota already exist (migration 0004, #44) but have gone
-- unused by any caller until now -- this issue is the first to actually set is_auto_request, via
-- internal/requests' new IsAutoRequest input field. No media_requests change needed here.
--
-- watchlist_sync_movies/watchlist_sync_tv are per-user opt-in toggles, matching upstream's
-- UserSettings.watchlistSyncMovies/watchlistSyncTv (nullable booleans there, falsy by default --
-- Castrarium uses plain NOT NULL booleans defaulting to false for the same effective behavior:
-- nobody's watchlist is synced until they explicitly opt in on their own profile).
ALTER TABLE users ADD COLUMN watchlist_sync_movies BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN watchlist_sync_tv BOOLEAN NOT NULL DEFAULT false;
