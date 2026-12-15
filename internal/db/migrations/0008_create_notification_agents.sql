-- Admin-configured outbound notification agents (#50). Modeled on the enabled/options shape of
-- seerr-team/seerr's NotificationAgentConfig (server/lib/settings/index.ts, read in full for
-- #49, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a). One row per agent type; options is
-- small and varies per type (webhook URL, bot token, etc.), so a JSONB column is simpler than a
-- wide table of mostly-null columns. Only discord/slack/telegram/webhook exist for this pass --
-- gotify/ntfy/pushbullet/pushover/webpush are tracked follow-ups (see #50's own issue body),
-- not silently dropped; adding a row for one of those agent types later needs no migration.

CREATE TABLE notification_agents (
    agent_type TEXT PRIMARY KEY,
    enabled    BOOLEAN NOT NULL DEFAULT false,
    options    JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
