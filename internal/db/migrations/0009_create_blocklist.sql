-- #51: admin-blocked titles. Modeled on seerr-team/seerr's Blocklist entity
-- (server/entity/Blocklist.ts, read in full this session, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a)
-- -- one row per blocked (tmdb_id, media_type) pair. blocked_by is NOT NULL (every block is an
-- explicit admin action, unlike upstream's optional eager user relation); blocklisted_tags
-- (upstream's automated tag-based auto-blocklisting) is out of scope -- every row here is a
-- manual block, a real tracked gap, not a silent drop.

CREATE TABLE blocklist (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tmdb_id     BIGINT NOT NULL,
    media_type  TEXT NOT NULL,
    title       TEXT,
    blocked_by  BIGINT NOT NULL REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tmdb_id, media_type)
);
