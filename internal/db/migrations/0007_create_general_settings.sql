-- Settings subsystem (#49). Modeled on the general-purpose subset of seerr-team/seerr's
-- MainSettings (server/lib/settings/index.ts, read in full this session, commit
-- a60e1da63d94d28c417141ce49eeb25faaaf4b5a) -- a single admin-editable row, replacing env-var-
-- only config for the fields it covers. Secrets (CASTRARIUM_TMDB_API_KEY, SMTP credentials,
-- etc.) deliberately stay env-var-only, never written here in plaintext.
--
-- A singleton row (id is always 1): simpler than upstream's JSON-file-backed settings object,
-- and consistent with Postgres already being Castrarium's one source of truth for everything
-- else. The full upstream MainSettings shape (cacheImages, blocklist region/language/tags,
-- mediaServerType, partialRequestsEnabled, youtubeUrl, versionCheck, and the entire
-- notifications/jobs/network sub-trees) is out of scope for this pass -- a real, tracked gap,
-- not a silent drop; #43's own settings store and #50/#51's upcoming work plug into this table
-- independently rather than waiting for it to cover everything upstream does.

CREATE TABLE general_settings (
    id                      BIGINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    application_title      TEXT NOT NULL DEFAULT 'Castrarium',
    discover_region         TEXT NOT NULL DEFAULT '',
    original_language       TEXT NOT NULL DEFAULT '',
    locale                  TEXT NOT NULL DEFAULT 'en',
    hide_available          BOOLEAN NOT NULL DEFAULT false,
    hide_requested          BOOLEAN NOT NULL DEFAULT false,
    enable_special_episodes BOOLEAN NOT NULL DEFAULT false,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO general_settings (id) VALUES (1);
