-- Per-indexer minimum seeders (#528/#349): Radarr/Sonarr's own
-- per-indexer "Minimum Seeders" advanced setting, called out as left out
-- of #349's own Seed Ratio/Seed Time port since nothing enforced it yet.
-- NULL means "use the project default" (autosearch's db.DefaultMinimumSeeders,
-- 5), same convention seed_ratio/seed_time already use for "no override".
ALTER TABLE indexers
    ADD COLUMN minimum_seeders INTEGER;
