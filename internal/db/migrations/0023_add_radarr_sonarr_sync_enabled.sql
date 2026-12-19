-- #299 ("Services tab: Sync Enabled (Radarr/Sonarr scan job)") -- the fifth and last of #267's
-- Services tab fields. Scoping note (job location/trigger/failure-recovery, before any code
-- landed) posted on the issue, per AGENTS.md's task-breakdown rule.
--
-- Gates the new internal/mediasync.Service's radarr-scan/sonarr-scan jobs (internal/jobs) per
-- server: "Scan Radarr/Sonarr for existing media and request status so users cannot request
-- content already available." False by default, matching Seerr's own default -- an admin opts
-- each server in explicitly.

ALTER TABLE radarr_servers ADD COLUMN sync_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE sonarr_servers ADD COLUMN sync_enabled BOOLEAN NOT NULL DEFAULT false;
