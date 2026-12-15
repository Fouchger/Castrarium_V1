#!/usr/bin/env bash
# Castrarium installer: checks for Docker + the Compose plugin, offers to install them if
# missing, fetches docker-compose.yml + .env.example if they aren't already here, and tells you
# what to fill in before starting -- it never starts the stack with placeholder values. Safe to
# re-run: every step is idempotent.
#
# Usage:
#   sudo bash -c "$(curl -fsSL https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker/install.sh)"
# (use this form, not `curl ... | bash` -- piping hands this script's stdin to the download
# itself, so its y/n prompts below can never read your answer; `bash -c "$(...)"` keeps stdin
# as your real terminal. The prompts also read from /dev/tty directly as a second line of
# defense, so the piped form still technically works -- it's just not what to document/use.)
# or, from a checkout:
#   bash deploy/docker/install.sh
set -euo pipefail

REPO_RAW_BASE="https://raw.githubusercontent.com/Fouchger/Castrarium/main/deploy/docker"
INSTALL_DIR="${CASTRARIUM_INSTALL_DIR:-$PWD}"

log() { printf '==> %s\n' "$1"; }
err() { printf 'error: %s\n' "$1" >&2; }

# Reads a y/N-style confirmation. When this script runs as `curl ... | bash`, stdin is the piped
# download itself, not the terminal -- a plain `read` would get an immediate EOF and, under
# `set -e`, silently exit the whole script right here. Read from /dev/tty instead, which is the
# real terminal whenever one is attached (true for everyone actually typing at a prompt, piped or
# not). With no tty at all (fully non-interactive, e.g. CI), fall back to $default rather than
# hanging or failing.
confirm() {
  local prompt="$1"
  local default="$2" # "y" or "n"
  local reply=""
  if [ -r /dev/tty ]; then
    read -r -p "$prompt" reply </dev/tty || reply=""
  fi
  if [ -z "$reply" ]; then
    reply="$default"
  fi
  case "$reply" in
    [yY] | [yY][eE][sS]) return 0 ;;
    *) return 1 ;;
  esac
}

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

  if ! confirm "Install Docker now via Docker's official convenience script (get.docker.com)? [y/N] " "n"; then
    err "Docker is required. Install it yourself (https://docs.docker.com/engine/install/) and"
    err "re-run this script."
    exit 1
  fi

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

  if ! confirm "Start Castrarium now with 'docker compose up -d'? [Y/n] " "y"; then
    log "Not starting. Run 'docker compose up -d' in $INSTALL_DIR when you're ready."
    exit 0
  fi

  docker compose up -d
  log "Castrarium is starting. Check 'docker compose ps', and once healthy, open"
  log "http://localhost:${CASTRARIUM_HTTP_PORT:-8080} (sign in with Plex or a Jellyfin admin"
  log "account to create the first/admin account -- see deploy/docker/README.md)."
}

main "$@"
