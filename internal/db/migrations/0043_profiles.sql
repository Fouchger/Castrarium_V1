-- Profiles per library (#532): a quality profile lists its qualities, their
-- order and size limits, and belongs to movies or to series. Delay and
-- release profiles join it.
ALTER TABLE quality_profile ADD COLUMN media_type TEXT NOT NULL DEFAULT 'movie'
    CHECK (media_type IN ('movie', 'series'));
ALTER TABLE quality_profile ADD COLUMN upgrade_allowed BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE quality_profile ADD COLUMN items JSONB NOT NULL DEFAULT '[]';

-- A profile used to be a cutoff alone: the lowest quality wanted and where
-- upgrading stopped. Keep exactly that.
WITH ladder AS (
    SELECT quality, rank FROM unnest(ARRAY[
        'Unknown', 'SDTV', 'DVD', 'HDTV-720p', 'WEBRip-720p', 'WEBDL-720p', 'Bluray-720p',
        'HDTV-1080p', 'WEBRip-1080p', 'WEBDL-1080p', 'Bluray-1080p', 'Remux-1080p',
        'HDTV-2160p', 'WEBRip-2160p', 'WEBDL-2160p', 'Bluray-2160p', 'Remux-2160p'
    ]) WITH ORDINALITY AS l(quality, rank)
)
UPDATE quality_profile p SET items = (
    SELECT jsonb_agg(jsonb_build_object(
        'quality', l.quality,
        'allowed', l.rank >= COALESCE((SELECT c.rank FROM ladder c WHERE lower(c.quality) = lower(p.cutoff)), 1)
    ) ORDER BY l.rank)
    FROM ladder l
);

ALTER TABLE quality_profile DROP CONSTRAINT quality_profile_name_key;
ALTER TABLE quality_profile ADD CONSTRAINT quality_profile_media_type_name_key UNIQUE (media_type, name);

-- Every existing profile is copied for series, and each series keeps its own.
INSERT INTO quality_profile (name, cutoff, is_default, media_type, upgrade_allowed, items)
    SELECT name, cutoff, is_default, 'series', upgrade_allowed, items
    FROM quality_profile WHERE media_type = 'movie' ORDER BY id;
UPDATE series_library s SET quality_profile_id = copy.id
    FROM quality_profile original, quality_profile copy
    WHERE original.id = s.quality_profile_id AND copy.media_type = 'series' AND copy.name = original.name;

-- Minutes, for the size limits.
ALTER TABLE series_library ADD COLUMN runtime INTEGER NOT NULL DEFAULT 0;
ALTER TABLE episode ADD COLUMN runtime INTEGER NOT NULL DEFAULT 0;

CREATE TABLE delay_profile (
    id SERIAL PRIMARY KEY,
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'series')),
    is_default BOOLEAN NOT NULL DEFAULT false,
    sort_order INTEGER NOT NULL DEFAULT 0,
    enable_usenet BOOLEAN NOT NULL DEFAULT true,
    enable_torrent BOOLEAN NOT NULL DEFAULT true,
    preferred_protocol TEXT NOT NULL DEFAULT 'torrent',
    usenet_delay INTEGER NOT NULL DEFAULT 0,
    torrent_delay INTEGER NOT NULL DEFAULT 0,
    bypass_if_highest_quality BOOLEAN NOT NULL DEFAULT false,
    tags INTEGER[] NOT NULL DEFAULT '{}'
);
INSERT INTO delay_profile (media_type, is_default, sort_order, bypass_if_highest_quality)
    VALUES ('movie', true, 2147483647, true), ('series', true, 2147483647, true);

CREATE TABLE release_profile (
    id SERIAL PRIMARY KEY,
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'series')),
    name TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT true,
    required TEXT[] NOT NULL DEFAULT '{}',
    ignored TEXT[] NOT NULL DEFAULT '{}',
    air_date_restriction BOOLEAN NOT NULL DEFAULT false,
    air_date_grace_period INTEGER NOT NULL DEFAULT 0,
    allow_season_pack_without_all_aired BOOLEAN NOT NULL DEFAULT false,
    indexer_ids INTEGER[] NOT NULL DEFAULT '{}',
    tags INTEGER[] NOT NULL DEFAULT '{}',
    excluded_tags INTEGER[] NOT NULL DEFAULT '{}'
);
