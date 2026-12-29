-- Step 1 of the download pipeline (#734, docs/design/download-pipeline.md section 4):
-- one record per download, its import plan, releases held back, events between
-- processes, and the persisted schedule (#571). Nothing reads the download
-- tables until design step 5.
CREATE TABLE download (
    id BIGSERIAL PRIMARY KEY,
    info_hash TEXT NOT NULL,
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'series', 'music', 'book', 'none')),
    movie_id INT REFERENCES movie_library(id) ON DELETE SET NULL,
    series_id INT REFERENCES series_library(id) ON DELETE SET NULL,
    state TEXT NOT NULL CHECK (state IN ('grabbing', 'downloading', 'import_pending', 'importing',
        'import_blocked', 'imported', 'removed', 'failed', 'ignored')),
    state_reason TEXT NOT NULL DEFAULT '',
    warnings JSONB NOT NULL DEFAULT '[]',
    title TEXT NOT NULL,
    release JSONB NOT NULL,
    indexer_id INT REFERENCES indexers(id) ON DELETE SET NULL,
    source TEXT NOT NULL CHECK (source IN ('search', 'rss', 'interactive', 'push', 'adopted', 'manual', 'filter')),
    kind TEXT NOT NULL DEFAULT 'acquire' CHECK (kind IN ('acquire', 'cross_seed')),
    category TEXT NOT NULL DEFAULT '',
    content_path TEXT,
    library_located BOOLEAN NOT NULL DEFAULT false,
    attempts INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ,
    added_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- A record can lose its title when the title is removed, never gain another's kind.
    CHECK (movie_id IS NULL OR media_type = 'movie'),
    CHECK (series_id IS NULL OR media_type = 'series')
);
CREATE UNIQUE INDEX download_active_hash ON download (info_hash)
    WHERE state NOT IN ('failed', 'removed', 'ignored');
CREATE INDEX download_state_idx ON download (state);
CREATE INDEX download_movie_id_idx ON download (movie_id);
CREATE INDEX download_series_id_idx ON download (series_id);

CREATE TABLE download_episode (
    download_id BIGINT NOT NULL REFERENCES download(id) ON DELETE CASCADE,
    episode_id INT NOT NULL REFERENCES episode(id) ON DELETE CASCADE,
    PRIMARY KEY (download_id, episode_id)
);
CREATE INDEX download_episode_episode_id_idx ON download_episode (episode_id);

CREATE TABLE download_file (
    id BIGSERIAL PRIMARY KEY,
    download_id BIGINT NOT NULL REFERENCES download(id) ON DELETE CASCADE,
    source TEXT NOT NULL,
    destination TEXT,
    episode_ids INT[] NOT NULL DEFAULT '{}',
    replaces TEXT[] NOT NULL DEFAULT '{}',
    backups TEXT[] NOT NULL DEFAULT '{}',
    status TEXT NOT NULL CHECK (status IN ('planned', 'placed', 'recorded', 'rejected', 'skipped')),
    reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX download_file_download_id_idx ON download_file (download_id);

CREATE TABLE pending_release (
    id BIGSERIAL PRIMARY KEY,
    media_type TEXT NOT NULL CHECK (media_type IN ('movie', 'series', 'music', 'book')),
    movie_id INT REFERENCES movie_library(id) ON DELETE CASCADE,
    series_id INT REFERENCES series_library(id) ON DELETE CASCADE,
    episode_ids INT[] NOT NULL DEFAULT '{}',
    title TEXT NOT NULL,
    info_hash TEXT,
    indexer_id INT REFERENCES indexers(id) ON DELETE SET NULL,
    release JSONB NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('search', 'rss', 'interactive', 'push', 'adopted', 'manual', 'filter')),
    reason TEXT NOT NULL CHECK (reason IN ('delay', 'client_unavailable', 'vpn_down')),
    added_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    release_at TIMESTAMPTZ,
    CHECK (num_nonnulls(movie_id, series_id) = 1),
    UNIQUE (indexer_id, title)
);

CREATE TABLE event (
    id BIGSERIAL PRIMARY KEY,
    type TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE event_delivery (
    event_id BIGINT NOT NULL REFERENCES event(id) ON DELETE CASCADE,
    consumer TEXT NOT NULL,
    attempts INT NOT NULL DEFAULT 0,
    done_at TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (event_id, consumer)
);
CREATE INDEX event_delivery_due_idx ON event_delivery (next_attempt_at) WHERE done_at IS NULL;

-- A task's interval and cron are NULL while it keeps its built-in interval.
CREATE TABLE schedule (
    name TEXT PRIMARY KEY,
    enabled BOOLEAN NOT NULL DEFAULT true,
    interval_minutes INT CHECK (interval_minutes >= 1),
    cron TEXT,
    last_run_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ,
    last_started_at TIMESTAMPTZ,
    last_duration_ms INT,
    CHECK (interval_minutes IS NULL OR cron IS NULL)
);

ALTER TABLE download_history
    ADD COLUMN download_id BIGINT REFERENCES download(id) ON DELETE SET NULL,
    ADD COLUMN series_id INT REFERENCES series_library(id) ON DELETE SET NULL,
    ADD COLUMN indexer_id INT REFERENCES indexers(id) ON DELETE SET NULL;
CREATE INDEX download_history_download_id_idx ON download_history (download_id);

ALTER TABLE release_blocklist
    ALTER COLUMN movie_id DROP NOT NULL,
    ADD COLUMN series_id INT REFERENCES series_library(id) ON DELETE CASCADE,
    ADD COLUMN episode_ids INT[] NOT NULL DEFAULT '{}',
    ADD COLUMN indexer_id INT REFERENCES indexers(id) ON DELETE SET NULL,
    ADD CONSTRAINT release_blocklist_one_target CHECK (num_nonnulls(movie_id, series_id) = 1);
