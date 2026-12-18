-- #143: General settings fields Seerr has that Castrarium was either missing or had as a
-- never-read "dead" column.
--
-- application_url: moves CASTRARIUM_APP_URL from env-var-only to DB-backed + editable here,
-- matching Seerr. Empty means "use the env var instead" -- see internal/auth's resolveAppURL.
--
-- partial_requests_enabled: gates whether a TV request shows a per-season picker (the backend
-- already supports requesting specific seasons via CreateTVRequestInput.Seasons; only the
-- all-seasons-only frontend flow currently exists) instead of always requesting every season.
--
-- hide_blocklisted: hides blocklisted titles from discover/search results. A new behavior, not
-- a relabeling -- Castrarium's blocklist previously had no effect on discover results at all.
ALTER TABLE general_settings
    ADD COLUMN application_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN partial_requests_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN hide_blocklisted BOOLEAN NOT NULL DEFAULT false;
