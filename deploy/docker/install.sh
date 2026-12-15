#!/usr/bin/env bash
# Castrarium installer: checks for Docker + the Compose plugin, offers to install them if
# missing, fetches docker-compose.yml + .env.example if they aren't already here, and tells you
# what to fill in before starting -- it never starts the stack with placeholder values. Safe to
# re-run: every step is idempotent.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/install.sh | bash
# or, from a checkout:
#   bash deploy/docker/install.sh
set -euo pipefail

REPO_RAW_BASE="https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker"
INSTALL_DIR="${CASTRARIUM_INSTALL_DIR:-$PWD}"

log() { printf '==> %s\n' "$1"; }
err() { printf 'error: %s\n' "$1" >&2; }

check_platform() {
  case "$(uname -s)" in
    Linux) ;;
    Darwin)
      err "This script installs Docker via its Linux convenience script, which doesn't apply on macOS."
      err "Install Docker Desktop instead: https://docs.docker.com/desktop/setup/install/mac-install/"
      exit 1
      ;;
    *)
      err "Unsupported platform for this script ($(uname -s))."
      err "On Windows, install Docker Desktop (https://docs.docker.com/desktop/setup/install/windows-install/)"
      err "and follow deploy/docker/README.md's PowerShell instructions instead."
      exit 1
      ;;
  esac
}

ensure_docker() {
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    log "Docker and the Compose plugin are already installed ($(docker --version))."
    return 0
  fi

  echo "Docker (with the Compose plugin) was not found on this system."
  echo "Supported install: any Linux distro Docker's own convenience script supports"
  echo "(Ubuntu, Debian, Fedora, RHEL/CentOS/Rocky, and others) -- see"
  echo "https://docs.docker.com/engine/install/ for the full list, including Raspberry Pi/arm64."
  echo

  if [ "$(id -u)" -ne 0 ]; then
    err "Installing Docker needs root. Re-run this script with sudo, or install Docker yourself"
    err "first (https://docs.docker.com/engine/install/) and re-run this script afterward."
    exit 1
  fi

  read -r -p "Install Docker now via Docker's official convenience script (get.docker.com)? [y/N] " reply
  case "$reply" in
    [yY] | [yY][eE][sS]) ;;
    *)
      err "Docker is required. Install it yourself (https://docs.docker.com/engine/install/) and"
      err "re-run this script."
      exit 1
      ;;
  esac

  log "Installing Docker via https://get.docker.com ..."
  curl -fsSL https://get.docker.com | sh

  if command -v systemctl >/dev/null 2>&1; then
    systemctl enable --now docker || true
  fi

  if ! docker compose version >/dev/null 2>&1; then
    err "Docker installed, but the Compose plugin still isn't available."
    err "See https://docs.docker.com/compose/install/"
    exit 1
  fi

  log "Docker installed: $(docker --version)"
}

fetch_if_missing() {
  file="$1"
  if [ -f "$file" ]; then
    log "$file already exists here, leaving it alone."
  else
    log "Downloading $file ..."
    curl -fsSL -o "$file" "$REPO_RAW_BASE/$file"
  fi
}

main() {
  check_platform
  ensure_docker

  mkdir -p "$INSTALL_DIR"
  cd "$INSTALL_DIR"
  log "Working directory: $INSTALL_DIR"

  fetch_if_missing docker-compose.yml
  fetch_if_missing .env.example

  if [ ! -f .env ]; then
    cp .env.example .env
    log "Created .env from .env.example."
    echo
    echo "Before starting Castrarium, edit .env (in $INSTALL_DIR) and set at least:"
    echo "  POSTGRES_PASSWORD, CASTRARIUM_TMDB_API_KEY, VPN_SERVICE_PROVIDER"
    echo "See that file's comments, and deploy/docker/README.md, for what each variable does."
    echo "Then re-run this script, or run: docker compose up -d"
    exit 0
  fi

  read -r -p "Start Castrarium now with 'docker compose up -d'? [Y/n] " reply
  case "$reply" in
    [nN] | [nN][oO])
      log "Not starting. Run 'docker compose up -d' in $INSTALL_DIR when you're ready."
      exit 0
      ;;
  esac

  docker compose up -d
  log "Castrarium is starting. Check 'docker compose ps', and once healthy, open"
  log "http://localhost:${CASTRARIUM_HTTP_PORT:-8080} (sign in with Plex or a Jellyfin admin"
  log "account to create the first/admin account -- see deploy/docker/README.md)."
}

main "$@"
