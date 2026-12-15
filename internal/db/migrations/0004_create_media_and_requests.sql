-- Media & Request data model (#42). Modeled on seerr-team/seerr's server/entity/Media.ts,
-- MediaRequest.ts, Season.ts, SeasonRequest.ts (read in full this session, commit
-- a60e1da63d94d28c417141ce49eeb25faaaf4b5a). Scope is schema + basic CRUD only -- the
-- request-creation business logic (quota checks, permission checks, auto-approval, override
-- rules, notifications) is #44's job, not this migration's or internal/db's.
--
-- Deliberately dropped from upstream's Media entity (out of scope for this issue, no such
-- feature exists in Castrarium yet, tracked as gaps rather than silently lost):
--   - Plex/Jellyfin library-match fields (ratingKey, plexRatingKeys, jellyfinMediaId,
--     mediaAddedAt, lastSeasonChange) -- there is no Plex/Jellyfin library-scan feature yet.
--   - downloadStatus / download-tracker integration -- no such subsystem is tracked on the
--     board yet.
--   - Tautulli URL fields -- no Tautulli integration is tracked.
-- serviceUrl (the Radarr/Sonarr web-UI deep link) is computed at read time once #43/#49 exist,
-- not stored.
--
-- "tags" on media_requests uses a native Postgres integer array, not upstream's CSV-in-a-text-
-- column transformer -- that was a SQLite/TypeORM-specific workaround Postgres doesn't need.

CREATE TABLE media (
    id                        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    media_type                TEXT NOT NULL CHECK (media_type IN ('movie', 'tv')),
    tmdb_id                   BIGINT NOT NULL,
    tvdb_id                   BIGINT NULL,
    imdb_id                   TEXT NULL,
    status                    SMALLINT NOT NULL DEFAULT 1,
    status_4k                 SMALLINT NOT NULL DEFAULT 1,
    service_id                BIGINT NULL,
    service_id_4k             BIGINT NULL,
    external_service_id       BIGINT NULL,
    external_service_id_4k    BIGINT NULL,
    external_service_slug    TEXT NULL,
    external_service_slug_4k TEXT NULL,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX media_tmdb_id_media_type_key ON media (tmdb_id, media_type);
CREATE UNIQUE INDEX media_tvdb_id_key ON media (tvdb_id) WHERE tvdb_id IS NOT NULL;

CREATE TABLE seasons (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    media_id      BIGINT NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    season_number INT NOT NULL,
    status        SMALLINT NOT NULL DEFAULT 1,
    status_4k     SMALLINT NOT NULL DEFAULT 1,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX seasons_media_id_idx ON seasons (media_id);
CREATE UNIQUE INDEX seasons_media_id_season_number_key ON seasons (media_id, season_number);

CREATE TABLE media_requests (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    media_id            BIGINT NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    requested_by_id     BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    modified_by_id      BIGINT NULL REFERENCES users (id) ON DELETE SET NULL,
    media_type          TEXT NOT NULL CHECK (media_type IN ('movie', 'tv')),
    status              SMALLINT NOT NULL DEFAULT 1,
    is_4k               BOOLEAN NOT NULL DEFAULT false,
    server_id           BIGINT NULL,
    profile_id          BIGINT NULL,
    root_folder         TEXT NULL,
    language_profile_id BIGINT NULL,
    tags                BIGINT[] NULL,
    is_auto_request     BOOLEAN NOT NULL DEFAULT false,
    ignore_quota        BOOLEAN NOT NULL DEFAULT false,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX media_requests_media_id_idx ON media_requests (media_id);
CREATE INDEX media_requests_requested_by_id_idx ON media_requests (requested_by_id);

CREATE TABLE season_requests (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id    BIGINT NOT NULL REFERENCES media_requests (id) ON DELETE CASCADE,
    season_number INT NOT NULL,
    status        SMALLINT NOT NULL DEFAULT 1,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX season_requests_request_id_idx ON season_requests (request_id);
CREATE UNIQUE INDEX season_requests_request_id_season_number_key ON season_requests (request_id, season_number);
