-- Configured external Radarr/Sonarr instances (#43) -- Castrarium talks to the user's own,
-- separately-run servers, it does not reimplement them (see docs/project-board.md's "V1 scope"
-- section). This is a standalone, minimal settings store for #43's own needs; #49 (Settings
-- subsystem) may later fold it into a general framework, but #43 doesn't wait on that.

CREATE TABLE radarr_servers (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name                  TEXT NOT NULL,
    hostname              TEXT NOT NULL,
    port                  INT NOT NULL,
    use_ssl               BOOLEAN NOT NULL DEFAULT false,
    url_base              TEXT NULL,
    api_key               TEXT NOT NULL,
    is_4k                 BOOLEAN NOT NULL DEFAULT false,
    is_default            BOOLEAN NOT NULL DEFAULT false,
    quality_profile_id    BIGINT NOT NULL,
    root_folder           TEXT NOT NULL,
    minimum_availability  TEXT NOT NULL DEFAULT 'released',
    tags                  BIGINT[] NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sonarr_servers (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name                  TEXT NOT NULL,
    hostname              TEXT NOT NULL,
    port                  INT NOT NULL,
    use_ssl               BOOLEAN NOT NULL DEFAULT false,
    url_base              TEXT NULL,
    api_key               TEXT NOT NULL,
    is_4k                 BOOLEAN NOT NULL DEFAULT false,
    is_default            BOOLEAN NOT NULL DEFAULT false,
    quality_profile_id    BIGINT NOT NULL,
    language_profile_id   BIGINT NULL,
    root_folder           TEXT NOT NULL,
    series_type           TEXT NOT NULL DEFAULT 'standard',
    season_folder         BOOLEAN NOT NULL DEFAULT true,
    tags                  BIGINT[] NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);
