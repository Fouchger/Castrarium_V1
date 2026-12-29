#!/usr/bin/env bash
#
# Castrarium — one-line Linux installer.
#
#   sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/install.sh)"
#
# Installs Docker (if it isn't already present), downloads the
# production docker-compose file, pulls the published image from GHCR,
# and starts the stack. No source checkout or build step needed on the
# target host.
#
# Safe to re-run: an existing .env is never overwritten, and
# `docker compose up -d` only recreates what actually changed.
#
# Override defaults via environment variables, e.g.:
#   sudo CASTRARIUM_TAG=dev bash -c "$(curl -fsSL .../install.sh)"
#
#   CASTRARIUM_DIR      Where to install (default: ~/castrarium, for whichever
#                       user ran `sudo` — not root's own home)
#   CASTRARIUM_TAG      Image tag to run (default: latest)
#   CASTRARIUM_PORT     Host port to publish (default: 5056)
#   CASTRARIUM_REPO_RAW Where to fetch docker-compose.release.yml/.env.example
#                       from (default: this repo's main branch) — for testing
#                       against an unmerged branch.
#
# Mapping extra host folders (e.g. separate physical drives) into Castrarium
# and/or qBittorrent isn't an install-time option — do it after first login,
# in Settings > External Folders (also offered as a step in first-run Setup),
# where you get immediate feedback if a path is wrong.

set -euo pipefail

# Resolve the invoking user's home even under sudo (where $HOME is often
# root's), so the default install dir — and its ownership, set at the end —
# land somewhere the person who ran this can browse without sudo.
if [[ -n "${SUDO_USER:-}" ]]; then
  REAL_USER="$SUDO_USER"
  REAL_HOME="$(getent passwd "$SUDO_USER" | cut -d: -f6)"
else
  REAL_USER=""
  REAL_HOME="$HOME"
fi

INSTALL_DIR="${CASTRARIUM_DIR:-${REAL_HOME}/castrarium}"
REPO_RAW="${CASTRARIUM_REPO_RAW:-https://raw.githubusercontent.com/Fouchger/Castrarium/main}"

# Re-running this installer to upgrade (its own documented, recommended use
# — see the "Upgrade:" line this script prints) must not silently reset a
# previously chosen tag/port back to the defaults just because
# CASTRARIUM_TAG/CASTRARIUM_PORT weren't passed again this time (#291): fall
# back to whatever's already in this install's docker-compose.yml, if any,
# before defaulting to latest/5056.
EXISTING_COMPOSE="${INSTALL_DIR}/docker-compose.yml"
if [[ -z "${CASTRARIUM_TAG:-}" && -f "$EXISTING_COMPOSE" ]]; then
  CASTRARIUM_TAG="$(sed -n 's#.*ghcr\.io/fouchger/castrarium:\([^'"'"']*\)#\1#p' "$EXISTING_COMPOSE" | head -1)"
fi
IMAGE_TAG="${CASTRARIUM_TAG:-latest}"

if [[ -z "${CASTRARIUM_PORT:-}" && -f "$EXISTING_COMPOSE" ]]; then
  CASTRARIUM_PORT="$(sed -n "s#.*'\\([0-9]*\\):5055'.*#\\1#p" "$EXISTING_COMPOSE" | head -1)"
fi
PORT="${CASTRARIUM_PORT:-5056}"

if [[ -t 1 ]]; then
  C_INFO=$'\033[36m'; C_OK=$'\033[32m'; C_WARN=$'\033[33m'; C_FAIL=$'\033[31m'; C_RESET=$'\033[0m'
else
  C_INFO=''; C_OK=''; C_WARN=''; C_FAIL=''; C_RESET=''
fi
info() { printf '%s==>%s %s\n' "$C_INFO" "$C_RESET" "$1"; }
ok()   { printf '%s  ok%s  %s\n' "$C_OK" "$C_RESET" "$1"; }
warn() { printf '%sWARN%s  %s\n' "$C_WARN" "$C_RESET" "$1"; }
fail() { printf '%sFAIL%s  %s\n' "$C_FAIL" "$C_RESET" "$1" >&2; exit 1; }

echo "Castrarium installer"
echo "====================="

# --- Preflight ---------------------------------------------------------
[[ "${EUID:-$(id -u)}" -eq 0 ]] || fail "Run with sudo: sudo bash -c \"\$(curl -fsSL ${REPO_RAW}/install.sh)\""
command -v curl >/dev/null 2>&1 || fail "curl is required but not found. Install curl and re-run."

# --- Docker ---------------------------------------------------------------
if command -v docker >/dev/null 2>&1; then
  ok "Docker already installed ($(docker --version))"
else
  info "Docker not found — installing via Docker's official convenience script ..."
  if curl -fsSL https://get.docker.com | sh; then
    ok "Docker installed"
  else
    fail "Docker install failed. On Fedora/RHEL/Rocky/CentOS, Docker's convenience script may not cover your release — install Docker Engine manually (see https://docs.docker.com/engine/install/) and re-run this script."
  fi
fi

systemctl enable --now docker >/dev/null 2>&1 || true

docker compose version >/dev/null 2>&1 \
  || fail "The 'docker compose' plugin isn't available. See https://docs.docker.com/compose/install/linux/ and re-run this script."
ok "Docker Compose plugin present ($(docker compose version --short 2>/dev/null))"

# --- Install files ----------------------------------------------------
mkdir -p "$INSTALL_DIR"
cd "$INSTALL_DIR"

# Each service keeps its data under its own appdata/<service> folder —
# visible on the host instead of hidden in a Docker-managed named volume.
mkdir -p appdata/postgres appdata/gluetun appdata/qbittorrent

info "Downloading docker-compose.yml (release) ..."
curl -fsSL "${REPO_RAW}/docker-compose.release.yml" -o docker-compose.yml.new
if [[ "$IMAGE_TAG" != "latest" ]]; then
  sed -i "s|ghcr.io/fouchger/castrarium:latest|ghcr.io/fouchger/castrarium:${IMAGE_TAG}|" docker-compose.yml.new
  sed -i "s|ghcr.io/fouchger/castrarium-cfsolver:latest|ghcr.io/fouchger/castrarium-cfsolver:${IMAGE_TAG}|" docker-compose.yml.new
  sed -i "s|ghcr.io/fouchger/castrarium-grabber:latest|ghcr.io/fouchger/castrarium-grabber:${IMAGE_TAG}|" docker-compose.yml.new
fi
if [[ "$PORT" != "5056" ]]; then
  sed -i "s|'5056:5055'|'${PORT}:5055'|" docker-compose.yml.new
fi

# .env holds VPN, qBittorrent and Docker Hub credentials: owner-only, including
# one left readable by an earlier version of this script.
umask 077
if [[ -f .env ]]; then
  warn "${INSTALL_DIR}/.env already exists — leaving its contents untouched"
else
  curl -fsSL "${REPO_RAW}/.env.example" -o .env
  ok "Wrote default .env (only needed for the Downloaders feature — see the wiki)"
fi

# CASTRARIUM_HOST_DIR tells gluetun/qbittorrent's bind mounts (in
# docker-compose.yml) this directory's real path on the host, since the app
# container also shells out `docker compose` against them over the mounted
# Docker socket (see internal/dockerctl) — unlike a relative path, this
# can't be left for the app to guess once at container start, and must stay
# correct across upgrades, so every run of this installer keeps it current,
# even on an existing .env left otherwise untouched above.
if grep -q '^CASTRARIUM_HOST_DIR=' .env 2>/dev/null; then
  sed -i "s|^CASTRARIUM_HOST_DIR=.*|CASTRARIUM_HOST_DIR=${INSTALL_DIR}|" .env
else
  printf '\nCASTRARIUM_HOST_DIR=%s\n' "$INSTALL_DIR" >> .env
fi
chmod 600 .env

# --- Images -------------------------------------------------------------
# Pulled before anything is stopped: if this fails, the install is untouched.
info "Pulling the ${IMAGE_TAG} image ..."
docker compose -f docker-compose.yml.new pull

# --- PostgreSQL major upgrade ------------------------------------------
# A newer postgres major cannot open the old data folder, so it is converted
# first (#717). The new compose file only replaces the old one afterwards: if
# the upgrade fails, this install is left as it was.
PG_MAJOR="$(sed -n 's/^ *image: postgres:\([0-9]*\).*/\1/p' docker-compose.yml.new | head -1)"
# The script also runs once the new data exists, to check that the old data
# has not been used since it was copied.
if [[ -n "$PG_MAJOR" ]] && compgen -G 'appdata/postgres/*/docker/PG_VERSION' >/dev/null; then
  curl -fsSL "${REPO_RAW}/scripts/upgrade-postgres.sh" -o upgrade-postgres.sh
  bash upgrade-postgres.sh "$INSTALL_DIR" "$PG_MAJOR" \
    || fail "The database upgrade failed. docker-compose.yml was not changed, so this install still runs as before."
fi

mv docker-compose.yml.new docker-compose.yml
ok "Wrote ${INSTALL_DIR}/docker-compose.yml (image tag: ${IMAGE_TAG}, port: ${PORT})"

# --- Start --------------------------------------------------------------
info "Starting Castrarium ..."
docker compose up -d

if [[ -n "$REAL_USER" ]]; then
  # Only the top-level dir and files Compose itself doesn't own — never
  # recurse into appdata/, whose contents each container's own entrypoint
  # (e.g. Postgres) sets ownership on for its own uid, not the host user.
  chown "$REAL_USER":"$REAL_USER" "$INSTALL_DIR" "$INSTALL_DIR"/docker-compose.yml "$INSTALL_DIR"/.env 2>/dev/null || true
fi

IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
echo
ok "Castrarium is starting up."
echo
echo "  URL:      http://${IP:-<this-host>}:${PORT}"
echo "  Files:    ${INSTALL_DIR}"
echo "  Logs:     docker compose -f ${INSTALL_DIR}/docker-compose.yml logs -f app"
echo "  Setup:    a new install asks for the setup token: docker compose -f ${INSTALL_DIR}/docker-compose.yml logs app | grep 'setup token'"
echo "  Upgrade:  re-run this installer (also adds new services), or for new images only: cd ${INSTALL_DIR} && docker compose pull && docker compose up -d"
echo
warn "The first account to sign in with the setup token becomes the admin. Set up"
warn "Castrarium now, before this port is reachable from anywhere you do not trust."
echo "The qBittorrent WebUI (8080) and gluetun control (8000) ports answer on this"
echo "host only; set CASTRARIUM_CONTROL_BIND=0.0.0.0 in .env to open them up."
echo "See: https://github.com/Fouchger/Castrarium/wiki/Authentication-Users-and-Permissions"
echo "Full docs: https://github.com/Fouchger/Castrarium/wiki/Production-Deployment"
