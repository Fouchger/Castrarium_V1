# internal/db/migrations

Forward-only SQL migrations, one file per schema change, applied in order at startup. Treat these as append-only history, never edit a migration that has already shipped.
