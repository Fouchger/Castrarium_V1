-- Settings > Media Management (#537): one row, holding what has been changed
-- from the defaults.
CREATE TABLE media_management (
    id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    settings JSONB NOT NULL DEFAULT '{}',
    naming JSONB NOT NULL DEFAULT '{}'
);
INSERT INTO media_management DEFAULT VALUES;
