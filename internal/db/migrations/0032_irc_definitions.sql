-- IRC instant-grab engine (#391): one row per tracker's announce channel,
-- plus the filters that decide what gets grabbed from it.
CREATE TABLE irc_definitions (
    id SERIAL PRIMARY KEY,
    indexer_id INTEGER REFERENCES indexers(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    server TEXT NOT NULL,
    port INTEGER NOT NULL,
    tls BOOLEAN NOT NULL DEFAULT true,
    channel TEXT NOT NULL,
    nick TEXT NOT NULL,
    invite_command TEXT,
    announce_pattern TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE irc_filters (
    id SERIAL PRIMARY KEY,
    irc_definition_id INTEGER NOT NULL REFERENCES irc_definitions(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    match_pattern TEXT,
    min_size_bytes BIGINT,
    max_size_bytes BIGINT,
    category TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true
);
