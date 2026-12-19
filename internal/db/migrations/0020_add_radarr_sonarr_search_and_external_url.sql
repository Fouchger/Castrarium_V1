-- #267: two of the Services tab fields Seerr's real RadarrModal/SonarrModal have that
-- radarr_servers/sonarr_servers never gained a column for -- verified against
-- src/components/Settings/RadarrModal/index.tsx and SonarrModal/index.tsx,
-- seerr-team/seerr commit 66153957142510de2e3a79012322ae67f95c824a.
--
-- prevent_search mirrors Seerr's own inverse-stored field name exactly (the UI shows "Enable
-- Automatic Search", checked by default, but the column -- and the Radarr/Sonarr API's own
-- searchForMovie/searchForMissingEpisodes flag it feeds -- is double-negative-named upstream
-- too): "Automatically trigger a search in Radarr/Sonarr when a request is approved."
--
-- external_url: "For clickable links on media pages when the hostname is not reachable from
-- outside your network." Stored here; the actual clickable link is #210's job
-- ("Open in Radarr/Sonarr deep link -- new infra"), not built by this migration.
--
-- Not included here (deliberately deferred, each needs more than a column -- see #267's own
-- remaining scope): tagRequests (needs get-or-create-tag logic against the live Radarr/Sonarr
-- API), the Sonarr-only anime quality/root-folder/language-profile/tag overrides, and
-- syncEnabled (Castrarium has no scan/reconciliation job at all yet to back it).

ALTER TABLE radarr_servers
    ADD COLUMN prevent_search BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN external_url   TEXT NULL;

ALTER TABLE sonarr_servers
    ADD COLUMN prevent_search BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN external_url   TEXT NULL;
