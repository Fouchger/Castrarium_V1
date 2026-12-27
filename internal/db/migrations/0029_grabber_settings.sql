-- Grabber module (#386): a single-row settings table for the Torznab-server
-- endpoint's own API key (#388), generated once on first use. Deliberately
-- not folded into any existing settings table: this key belongs to the
-- grabber service, not the main app.
CREATE TABLE grabber_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    torznab_api_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
