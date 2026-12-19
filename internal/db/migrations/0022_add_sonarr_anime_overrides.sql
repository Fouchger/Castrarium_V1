-- #298 ("Sonarr anime-specific quality/root-folder/language-profile/tag overrides") -- the fourth
-- of #267's Services tab fields -- verified against src/components/Settings/SonarrModal/index.tsx
-- and server/subscriber/MediaRequestSubscriber.ts's sendToSonarr (both read in full), seerr-team/
-- seerr commit 66153957142510de2e3a79012322ae67f95c824a.
--
-- A series matching TMDB's own ANIME_KEYWORD_ID (210024, internal/metadata.AnimeKeywordID) uses
-- these in place of the server's normal quality profile/root folder/language profile/tags/series
-- type -- each falling back to the normal field when its anime-specific override is unset (NULL,
-- or '' for the root folder). See internal/requests/tv.go's sendSeriesToSonarr.

ALTER TABLE sonarr_servers ADD COLUMN active_anime_profile_id BIGINT NULL;
ALTER TABLE sonarr_servers ADD COLUMN active_anime_language_profile_id BIGINT NULL;
ALTER TABLE sonarr_servers ADD COLUMN active_anime_directory TEXT NULL;
ALTER TABLE sonarr_servers ADD COLUMN anime_series_type TEXT NOT NULL DEFAULT 'anime';
ALTER TABLE sonarr_servers ADD COLUMN anime_tags BIGINT[] NULL;
