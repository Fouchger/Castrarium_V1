-- #297 ("Tag Requests"): the third of #267's Services tab fields -- verified against
-- src/components/Settings/RadarrModal/index.tsx and SonarrModal/index.tsx, and
-- server/subscriber/MediaRequestSubscriber.ts's sendToRadarr/sendToSonarr (both read in full),
-- seerr-team/seerr commit 66153957142510de2e3a79012322ae67f95c824a.
--
-- "Automatically add an additional tag with the requester's user ID & display name" -- when on,
-- internal/requests resolves-or-creates a per-requester tag on the target server at grab time
-- and appends it to the grab's own tags list. See 0020's own comment for why this wasn't bundled
-- with prevent_search/external_url: it needs real get-or-create-tag logic against the live
-- Radarr/Sonarr API, not just a stored flag.

ALTER TABLE radarr_servers ADD COLUMN tag_requests BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE sonarr_servers ADD COLUMN tag_requests BOOLEAN NOT NULL DEFAULT false;
