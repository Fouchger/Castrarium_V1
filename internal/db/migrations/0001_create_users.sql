-- Users table for local, Plex, and Jellyfin/Emby login. Plex/Jellyfin columns are nullable and
-- unused until their own issues land (#6 epic, Login & Search) -- only local auth (#17) writes
-- rows today, always with user_type = 'local' and a non-null password_hash.
--
-- Schema design adapted from seerr-team/seerr's server/entity/User.ts (read at commit
-- a60e1da63d94d28c417141ce49eeb25faaaf4b5a); see /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
-- Session data intentionally has no table here -- sessions are Redis-backed (internal/cache),
-- unlike upstream's Postgres-backed sessions; see issue #16.

CREATE TABLE users (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email                TEXT NOT NULL UNIQUE,
    password_hash        TEXT NULL,
    user_type            TEXT NOT NULL CHECK (user_type IN ('local', 'plex', 'jellyfin')),
    permissions          BIGINT NOT NULL DEFAULT 0,
    plex_id              TEXT NULL,
    plex_token           TEXT NULL,
    jellyfin_user_id     TEXT NULL,
    jellyfin_device_id   TEXT NULL,
    jellyfin_auth_token  TEXT NULL,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
