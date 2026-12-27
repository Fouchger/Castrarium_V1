-- Indexer proxies (#349/#211), Prowlarr's Settings > Indexers > Proxies:
-- a named HTTP or Socks5 proxy an indexer opts into by sharing a tag with
-- it (same tag-intersection mechanism Prowlarr uses), for an indexer
-- whose Cloudflare IP-reputation score blocks every datacenter egress IP
-- regardless of browser-fingerprint stealth (#211) -- no amount of
-- browser-side work fixes that; only a residential/mobile-carrier-
-- reputation egress IP does, which is what a proxy here supplies.
CREATE TABLE indexer_proxies (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    username TEXT NOT NULL DEFAULT '',
    password TEXT NOT NULL DEFAULT '',
    -- Comma-delimited, matching indexers.tags's own convention (see
    -- 0010_indexers.sql) -- an indexer uses this proxy if it shares at
    -- least one tag with it.
    tags TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
