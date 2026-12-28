-- Per-indexer seed ratio/time limits (#349, Prowlarr's Seed Ratio/Seed
-- Time on a torrent indexer's advanced settings): applied to qbittorrent
-- at grab time via its own ratioLimit/seedingTimeLimit add-torrent
-- params, same as Prowlarr threads these to its own download clients.
-- NULL means "no override" -- qbittorrent's own default limits apply,
-- same as before this column existed.
ALTER TABLE indexers
    ADD COLUMN seed_ratio DOUBLE PRECISION,
    ADD COLUMN seed_time INTEGER;
