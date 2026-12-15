# internal/db

PostgreSQL access layer. Migrations in db/migrations (forward-only, one file per change). Domain packages talk to Postgres through repositories defined here, never with raw sql.DB elsewhere.
