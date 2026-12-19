-- #336: a cross-cutting avatar system. Not a port -- this is a URL column populated from Plex's
-- own account `thumb` field or a constructed Jellyfin per-user image URL at login time (see
-- internal/auth's LoginWithPlex/LoginWithJellyfin); NULL for a local account, which the frontend
-- falls back to generated initials for.
ALTER TABLE users ADD COLUMN avatar_url TEXT;
