-- #151 adds PermissionRecentView (1<<23 = 8388608) and PermissionWatchlistView (1<<24 =
-- 16777216), gating two features (Discover's Recently Added row, seeing another user's Plex
-- watchlist from their admin detail page) that previously had no permission check at all --
-- every signed-in user could already see them. Introducing the gate without this backfill would
-- be a real regression for every existing account: they'd instantly lose access to something
-- they already had, not because an admin chose to restrict it, just because the bit didn't
-- exist yet when their row was created. Grant both bits to every existing user once, matching
-- the access they already effectively had; new accounts get them (or not) from whatever
-- DefaultPermissions/per-user settings an admin configures going forward, same as any other bit.
UPDATE users SET permissions = permissions | 8388608 | 16777216;
