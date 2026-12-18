-- #170 (Recently Watched slider): Tautulli connection settings, verified against seerr-team/
-- seerr's own TautulliSettings shape (server/lib/settings/index.ts) and TautulliAPI client
-- (server/api/tautulli.ts), commit 66153957142510de2e3a79012322ae67f95c824a. Tautulli is a
-- separate, user-run application that monitors a Plex Media Server and records watch history --
-- Castrarium talks to its REST API as a client, the same posture as Radarr/Sonarr/qBittorrent,
-- never vendoring or reimplementing its own watch-tracking logic.
--
-- A singleton row (id is always 1), same convention as general_settings -- see that migration's
-- own comment for why. api_key is a real secret (grants read access to Tautulli's own watch-
-- history data), but unlike the application-level secrets general_settings' own header calls
-- out (TMDB/SMTP, which stay env-var-only), this one is genuinely admin-editable per-instance
-- config with no equivalent env var, matching how Radarr/Sonarr/notification-agent API keys are
-- already stored in this same database.
CREATE TABLE tautulli_settings (
    id         BIGINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    hostname   TEXT NOT NULL DEFAULT '',
    port       INTEGER NOT NULL DEFAULT 8181,
    use_ssl    BOOLEAN NOT NULL DEFAULT false,
    url_base   TEXT NOT NULL DEFAULT '',
    api_key    TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO tautulli_settings (id) VALUES (1);
