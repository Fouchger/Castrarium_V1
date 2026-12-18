-- #200: Settings -> Updates (changelog + update-available check). Adds Seerr's own
-- "versionCheck" field (server/lib/settings/index.ts's MainSettings, the same upstream file
-- already cited for this table's other columns -- see migration 0007/0010 and
-- THIRD_PARTY_LICENSES/seerr/NOTICE.md's general_settings.go entry) onto the existing
-- general_settings singleton row, same pattern as migration 0010's default_permissions: one
-- more column, not a new table/concern needing its own CRUD.
--
-- Defaults to true (checked), matching Seerr's own default -- an admin who wants it off opts out
-- from the General settings tab, they don't opt in.
ALTER TABLE general_settings ADD COLUMN version_check BOOLEAN NOT NULL DEFAULT true;
