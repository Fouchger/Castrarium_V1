-- Settings > Connect (#541): connections to other services, each with its own
-- triggers, for movies, series or both.
CREATE TABLE connection (
    id SERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    implementation TEXT NOT NULL,
    movies BOOLEAN NOT NULL DEFAULT true,
    series BOOLEAN NOT NULL DEFAULT true,
    triggers TEXT[] NOT NULL DEFAULT '{}',
    include_health_warnings BOOLEAN NOT NULL DEFAULT false,
    tags INTEGER[] NOT NULL DEFAULT '{}',
    settings JSONB NOT NULL DEFAULT '{}'
);

-- The build last seen running, for the Application Update trigger.
CREATE TABLE app_version (
    id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    commit TEXT NOT NULL
);
