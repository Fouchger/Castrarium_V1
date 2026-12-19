# deploy/docker

`Dockerfile` builds Castrarium's production image: a multi-stage build (frontend assets ->
Go binary -> minimal Alpine runtime, no build toolchain in the final layer). `docker-compose.yml`
is the production deployment profile: Castrarium + Postgres + Redis + the externally-run,
unmodified Gluetun and qBittorrent images. See `/THIRD_PARTY_LICENSES/gluetun` and
`/qbittorrent` for the integration boundary — Castrarium never builds a custom image derived
from theirs.

`docker-compose.dev.yml` is a **separate, local-dev-only** file: just Postgres + Redis, for
`go run ./cmd/castrarium` against while developing. Don't confuse the two.

## Requirements

**📱 Supported systems**
- Linux — anything Docker's own install script supports: Ubuntu, Debian, Fedora,
  RHEL/CentOS/Rocky, and others, including Raspberry Pi/arm64. This is the primary target.
- Windows or macOS with [Docker Desktop](https://www.docker.com/products/docker-desktop/)
  installed — see the Windows block further down; macOS works the same way via Desktop, just
  substitute its shell equivalents.

**⚡ Prerequisites**
- Nothing beyond Docker itself — `install.sh` below checks for it (and the Compose plugin) and
  offers to install it via Docker's own official script if missing.
- A [TMDB API key](https://www.themoviedb.org/settings/api) (free), and your own already-running
  Radarr and/or Sonarr instance(s) to actually fulfill requests against.
- A Plex account, or a Jellyfin server you're an administrator on — one of these is required to
  create the first (admin) account; see "First run" below.

**🚨 Limitations (v0.1.6)**
- No self-serve local sign-up — see "First run" below.
- Indexers, Downloaders, Movies, TV Series, Music, and Subtitles milestones are not part of this
  release — see the root [`README.md`](../../README.md)'s feature table and
  [`CHANGELOG.md`](../../CHANGELOG.md).

## Running the production profile

You don't need a full clone of this repository to run Castrarium.

### Linux (recommended — one command)

```bash
mkdir castrarium && cd castrarium
sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/install.sh)"
```

Run it exactly like that — `sudo bash -c "$(curl ...)"`, not `curl ... | bash` — because the
script asks a couple of yes/no questions, and piping into `bash` hands its stdin to the download
itself instead of your terminal, so it can never actually read your answer. `bash -c "$(...)"`
avoids that: the whole script becomes a single argument, stdin stays yours. (The script also
reads its prompts from `/dev/tty` directly as a second line of defense, so even `curl ... | bash`
works — but the form above is the one to actually use and document.)

If you'd rather not run the whole thing as root: install Docker yourself first
(https://docs.docker.com/engine/install/), then drop `sudo` — the script only asks for root when
it actually needs to install something.

`install.sh` checks for Docker + Compose (offering to install them if missing), fetches
`docker-compose.yml` and `.env.example` if they aren't already present, then **builds `.env` for
you through a few guided screens** instead of leaving you to hand-edit it:
- `POSTGRES_PASSWORD` is generated automatically — nothing to enter.
- `CASTRARIUM_TMDB_API_KEY` — pastes in the key you created at the link it shows you.
- `VPN_SERVICE_PROVIDER` — pick from a menu of every provider Gluetun actually supports, then the
  matching OpenVPN username/password or WireGuard key. Picking "custom" tells you it needs its
  own config file this compose profile doesn't set up, and skips the credential prompts.

Everything else keeps `.env.example`'s defaults — edit `.env` by hand afterward for anything
optional (SMTP, Jellyfin, the app URL). Re-run the script (or just run
`docker compose pull && docker compose up -d` yourself) once `.env` looks right to actually start
the stack. Safe to re-run any time — an existing `.env` is left alone, and every other step only
acts on what's actually missing; re-running it also pulls whatever image the registry currently
has for the tag in `docker-compose.yml` (see "Upgrading to a new release" below), which
`docker compose up -d` alone does not do.

Every time the script actually starts the stack, it also syncs Postgres onto whatever
`POSTGRES_PASSWORD` is currently in `.env` before starting Castrarium itself. Postgres only
applies that variable once, the very first time its data volume is created — if you edit
`POSTGRES_PASSWORD` in an existing `.env` later (or regenerate `.env` entirely), the already-
initialized database is left on the *old* password, and Castrarium then fails to connect. Running
`install.sh` again fixes this automatically; if you're starting the stack by hand instead (plain
`docker compose up -d`, e.g. on Windows), and you change `POSTGRES_PASSWORD` after the first run,
sync it yourself the same way:

```bash
docker compose up -d --wait postgres redis
docker compose exec -T postgres psql -U castrarium -d castrarium \
  -c "ALTER USER castrarium WITH PASSWORD '<the value currently in .env>';"
docker compose up -d
```

### Windows (PowerShell, with Docker Desktop already installed)

```powershell
mkdir castrarium; cd castrarium
curl.exe -LO https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/docker-compose.yml
curl.exe -LO https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/.env.example
copy .env.example .env   # then edit .env with your real values — see the comments in that file
docker compose pull
docker compose up -d
```

### Either way

This pulls the published image (`ghcr.io/fouchger/castrarium`, see the `image:` line in
`docker-compose.yml`) rather than building anything locally. Castrarium runs its own Postgres
migrations at startup — nothing extra to do for that. The `castrarium` service's health check
hits its own `/healthz`, which itself checks Postgres and Redis connectivity.

### Data location and container names (#114)

Every service's data lives under `./appdata/<service>` — a bind mount, not a named Docker
volume, so backing it up is just copying a folder (`appdata/postgres`, `appdata/redis`,
`appdata/gluetun`, `appdata/qbittorrent`, and as of `#199`, `appdata/backup` — the `castrarium`
service's own first persistent volume, mounted to `/appbackup` and holding the Settings -> Backup
tab's `pg_dump` archives). Relative to wherever `docker-compose.yml` itself sits:
for a normal install via `install.sh` from an empty `castrarium/` directory, that's
`~/castrarium/appdata/<service>` (or wherever you ran `mkdir ... && cd ...` above). Each
container also gets a predictable `container_name`: `castrarium-app`, `castrarium-postgres`,
`castrarium-redis`, `castrarium-gluetun`, `castrarium-qbittorrent`.

**Upgrading an existing deployment that predates this**: your data is sitting in named Docker
volumes (`docker volume ls`), which does not move itself. Stop the stack first
(`docker compose down`), then copy each volume's contents into the matching
`./appdata/<service>` directory before starting it back up, e.g. for Postgres:

```bash
docker run --rm -v castrarium_postgres-data:/from -v "$PWD/appdata/postgres:/to" alpine cp -a /from/. /to/
```

(repeat for `redis-data` → `appdata/redis`, `gluetun-data` → `appdata/gluetun`,
`qbittorrent-config` → `appdata/qbittorrent` — the exact volume name Docker generated is
whatever `docker volume ls` shows, usually `<project-name>_<volume-name>`). Starting a **fresh**
install needs none of this — `docker compose up -d` creates the `appdata/` subfolders itself.

### Upgrading to a new release

`docker-compose.yml`'s `castrarium` service tracks the `image:` tag it was set up with (`latest`
by default). Docker does **not** check the registry for a newer build on its own —
`docker compose up -d` only starts whatever image is already cached locally under that tag, even
after a new version has been published. To actually pick up a new release:

```bash
cd ~/castrarium   # or wherever docker-compose.yml lives
docker compose pull
docker compose up -d
```

Re-running `install.sh` does this too (it leaves your existing `docker-compose.yml`/`.env` alone
and pulls before starting). Your data is unaffected either way — it's on disk under
`./appdata/<service>`, not inside the image.

### First run: creating the admin account

The very first account becomes the admin, whichever way you create it: sign in with **Plex**
(this is also how real seerr-team/seerr-style setups work), sign in with a **Jellyfin account that
is an administrator on its own server** (the login form also asks for an email the first time,
since Castrarium needs one to create the account), or **create a local admin account directly**
with just an email and password — a Castrarium-specific option real Seerr doesn't have, for anyone
who doesn't use Plex or Jellyfin at all. Whichever you pick, Castrarium shows only this setup
screen until that first account exists — the normal sign-in page (no sign-up option) appears for
everyone after that. After the first sign-in, the admin can create local email/password accounts
for everyone else from the settings area.

### Building the image yourself instead

Only needed if you're testing an unreleased change, not for a normal install:

```powershell
git clone https://github.com/Fouchger/Castrarium.git
cd Castrarium
docker build -f deploy/docker/Dockerfile -t castrarium:local .
```

(run from the repository root — the Dockerfile's build context is the whole repo, since it needs
both `web/` and the Go source.) Then point `docker-compose.yml`'s `castrarium` service at
`build:` instead of `image:` as shown in that file's own comment.

## Naming hazard, read before touching `docker-compose.dev.yml`

This machine also runs an unrelated project under the Docker Compose project name
`castrarium-dev` (a different repository entirely). `docker-compose.dev.yml`'s project name is
deliberately `castrarium-platform-dev` — never rename it (or its services/containers) back to
anything starting with plain `castrarium-dev`. Doing so makes Docker Compose treat this file's
services as part of *that* project, and `docker compose up` will recreate (stop and replace) its
live containers. This happened once already; recovery was possible only because its data lived
in a separately-named volume that survived the container replacement. Always bring that stack up
with its own project name intact, e.g. from this directory: `docker compose -f
docker-compose.dev.yml up -d` (the `name:` field in the file already pins it — don't override it
with `-p castrarium-dev`).

This production profile's own project name (`castrarium`, set via this file's own `name:` field)
doesn't collide with that unrelated project either way, but keep the same discipline: don't
override it with `-p` to something else.
