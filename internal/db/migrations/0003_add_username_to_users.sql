-- Admin-managed accounts (#29) can set a display username separate from email, matching
-- upstream's User entity (server/entity/User.ts) having both fields -- Castrarium's original
-- schema (migration 0001) only had email. Nullable: most accounts (Plex/Jellyfin SSO) have no
-- reason to set one.

ALTER TABLE users
    ADD COLUMN username TEXT NULL;
