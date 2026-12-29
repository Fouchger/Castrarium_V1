# Upgrading

Re-run the installer:

```
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
```

## PostgreSQL 18 to 19

PostgreSQL cannot open the data of an older major version, so the installer converts it before it replaces
`docker-compose.yml`:

1. It stops the app, grabber and database.
2. It dumps every database to `appdata/backups/castrarium/postgres-18-to-19-<time>/`.
3. It restores the dumps into PostgreSQL 19 in a staging folder and compares every table's row count.
4. It moves the result to `appdata/postgres/19` and starts the new stack.

The old data stays in `appdata/postgres/18`; delete it once you are happy. If PostgreSQL 18 runs again after the
upgrade, the installer says that the copy is out of date instead of switching to it. You need free space of at
least twice the size of that folder. If anything fails, `docker-compose.yml` is not changed and the old containers
are started again.

The in-app update does not change the PostgreSQL major version, so it is not affected.

### Without the installer

If you manage the compose file yourself, run the upgrade before you start the new one:

```
sudo bash scripts/upgrade-postgres.sh <install directory> 19
docker compose up -d
```

`there appears to be PostgreSQL data in /var/lib/postgresql/18/docker` in the database log means this step was
skipped. Run it now; no data has been changed.

### Development stack

`docker-compose.dev.yml` keeps its data in a named volume, which the script does not convert. Discard it:

```
docker compose -f docker-compose.dev.yml down -v
```
