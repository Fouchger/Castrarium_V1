# Backup and restore

A backup is a zip holding the database and `.env`: everything Castrarium cannot
recreate. It does not hold your media. Backups contain passwords and API keys,
so store copies as carefully as the originals.

They are written to `appdata/backups/castrarium/` in the install folder:

| Folder | When | Kept |
|---|---|---|
| `scheduled/` | Weekly | 28 days |
| `update/` | Before an upgrade changes the database, and before a restore | 28 days |
| `manual/` | When you ask | Until you delete them |

A copy on the same disk does not protect against losing that disk. Copy the
folder somewhere else.

## In the app

**System > Backups** (`/system/backups`) lists the backups. There you can make one, download or delete one, and
restore one from the list or from a file on your computer. Castrarium restarts when a restore finishes.

## API

Administrators only. `{id}` is `<type>/<file name>`, as the list returns it.

| Request | Does |
|---|---|
| `GET /api/v1/system/backup` | List |
| `POST /api/v1/system/backup` | Back up now |
| `GET /api/v1/system/backup/{id}` | Download |
| `DELETE /api/v1/system/backup/{id}` | Delete |
| `POST /api/v1/system/backup/restore/{id}` | Restore, then restart the app |
| `POST /api/v1/system/backup/restore/upload` | The same, from a `.zip` sent as the form field `restore` |

## Restore from the command line

Use this on a new install, or when the app will not start. For a new machine,
copy the backup into `appdata/backups/castrarium/manual/` first.

```bash
docker compose stop app grabber
docker compose run --rm app restore /workspace/appdata/backups/castrarium/manual/<file>.zip
docker compose up -d
```

The backup is loaded into a new database, which replaces the current one only if
that fully succeeds. A damaged file, or one from a newer version of Castrarium,
changes nothing. `CASTRARIUM_HOST_DIR` in `.env` keeps this machine's value.
