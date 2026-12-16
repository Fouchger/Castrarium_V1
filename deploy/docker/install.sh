#!/usr/bin/env bash
# Castrarium installer: checks for Docker + the Compose plugin, offers to install them if
# missing, fetches docker-compose.yml + .env.example if they aren't already here, and tells you
# what to fill in before starting -- it never starts the stack with placeholder values. Safe to
# re-run: every step is idempotent, and re-running it on an already-set-up host also pulls
# whatever image the compose file's `image:` tag currently resolves to on the registry (e.g. to
# pick up a new release) -- `docker compose up -d` alone does NOT do this; it only starts
# whatever image is already cached locally under that tag.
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

# Castrarium's own whiptail package name varies by distro family; `newt` (Debian/Ubuntu) and
# `newt` (Fedora/RHEL too, same upstream project) both provide the `whiptail` binary. Installed
# the same way Docker is -- confirm first, since it modifies the system.
ensure_whiptail() {
  if command -v whiptail >/dev/null 2>&1; then
    return 0
  fi

  echo "whiptail (used for the setup screens below) was not found."
  if [ "$(id -u)" -ne 0 ]; then
    err "Installing it needs root. Re-run this script with sudo, or install it yourself"
    err "(the 'newt' or 'whiptail' package for your distro) and re-run this script afterward."
    exit 1
  fi

  if ! confirm "Install whiptail now? [y/N] " "n"; then
    err "whiptail is required for the guided setup. Install it yourself and re-run this script,"
    err "or edit .env.example by hand (copy it to .env first)."
    exit 1
  fi

  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -qq && apt-get install -y -qq whiptail
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y newt
  elif command -v yum >/dev/null 2>&1; then
    yum install -y newt
  elif command -v pacman >/dev/null 2>&1; then
    pacman -Sy --noconfirm libnewt
  else
    err "Don't know how to install whiptail on this distro. Install the 'newt' (or 'whiptail')"
    err "package yourself and re-run this script."
    exit 1
  fi

  if ! command -v whiptail >/dev/null 2>&1; then
    err "whiptail still isn't available after attempting to install it."
    exit 1
  fi
}

# Alphanumeric only -- this value is embedded directly in a Postgres connection URL
# (postgres://castrarium:$POSTGRES_PASSWORD@postgres:5432/...) in docker-compose.yml, so
# URL-special characters (@ / : # ? %) would break it rather than just needing escaping.
generate_postgres_password() {
  # `head -c 32` closing the pipe early sends `tr` a SIGPIPE; under `pipefail` that reads as the
  # whole pipeline failing even though the output itself is already complete and correct by then
  # -- `|| true` swallows that harmless artifact rather than killing the script via `set -e`.
  tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32 || true
}

# Gluetun's exact supported VPN_SERVICE_PROVIDER values, verified against
# github.com/qdm12/gluetun internal/constants/providers/providers.go (commit
# 0e731300e93be72aa2fce55f9be6b35ca1cc4ad5) -- not guessed. "custom" is handled separately since
# it needs a mounted config file this compose profile doesn't set up.
VPN_PROVIDERS="airvpn Cyberghost expressvpn Fastestvpn giganews hidemyass ipvanish ivpn mullvad nordvpn privado
private-internet-access Privatevpn protonvpn purevpn slickvpn surfshark torguard vpnsecure
vpn-unlimited vyprvpn windscribe custom"

# Maps a whiptail-safe menu tag back to Gluetun's real provider string (the handful with spaces
# can't be menu tags as-is).
vpn_provider_value() {
  case "$1" in
    private-internet-access) echo "private internet access" ;;
    vpn-unlimited) echo "vpn unlimited" ;;
    *) echo "$1" ;;
  esac
}

# Builds a whiptail-safe .env from .env.example via a guided setup instead of leaving it to be
# hand-edited: auto-generates POSTGRES_PASSWORD, and prompts for CASTRARIUM_TMDB_API_KEY and
# VPN_SERVICE_PROVIDER (+ the matching VPN credentials) -- the three values docker-compose.yml
# actually requires (`:?` in its environment block). Everything else keeps .env.example's
# defaults; edit .env afterward for anything optional (SMTP, Jellyfin, app URL, etc.).
generate_env() {
  cp .env.example .env

  local pg_password
  pg_password="$(generate_postgres_password)"
  sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=${pg_password}|" .env
  log "Generated a random POSTGRES_PASSWORD."

  local tmdb_key=""
  while [ -z "$tmdb_key" ]; do
    tmdb_key="$(whiptail --inputbox \
      "TMDB API key (free -- create one at https://www.themoviedb.org/settings/api, then paste it here):" \
      10 70 3>&1 1>&2 2>&3 </dev/tty)" || {
      err "A TMDB API key is required. Re-run this script when you have one."
      exit 1
    }
  done
  sed -i "s|^CASTRARIUM_TMDB_API_KEY=.*|CASTRARIUM_TMDB_API_KEY=${tmdb_key}|" .env

  local menu_args=()
  local p
  for p in $VPN_PROVIDERS; do
    menu_args+=("$p" "")
  done
  local provider_tag
  provider_tag="$(whiptail --menu "Choose your VPN provider (for Gluetun):" 22 70 14 \
    "${menu_args[@]}" 3>&1 1>&2 2>&3 </dev/tty)" || {
    err "A VPN provider is required. Re-run this script when you've chosen one."
    exit 1
  }
  local provider_value
  provider_value="$(vpn_provider_value "$provider_tag")"
  sed -i "s|^VPN_SERVICE_PROVIDER=.*|VPN_SERVICE_PROVIDER=${provider_value}|" .env

  if [ "$provider_tag" = "custom" ]; then
    whiptail --msgbox "The 'custom' provider needs its own OpenVPN/WireGuard config file mounted\
 into the gluetun container -- this compose profile doesn't set that up yet. See\
 https://github.com/qdm12/gluetun-wiki/blob/main/setup/providers/custom.md and edit\
 docker-compose.yml + .env by hand." 12 70 </dev/tty
  else
    local vpn_type
    vpn_type="$(whiptail --menu "VPN protocol for $provider_value:" 12 60 2 \
      openvpn "OpenVPN (username/password)" \
      wireguard "WireGuard (private key)" \
      3>&1 1>&2 2>&3 </dev/tty)" || {
      err "A VPN protocol is required. Re-run this script when you've chosen one."
      exit 1
    }
    sed -i "s|^VPN_TYPE=.*|VPN_TYPE=${vpn_type}|" .env

    if [ "$vpn_type" = "openvpn" ]; then
      local ovpn_user ovpn_pass
      ovpn_user="$(whiptail --inputbox "OpenVPN username for $provider_value:" 10 70 3>&1 1>&2 2>&3 </dev/tty)" || true
      ovpn_pass="$(whiptail --passwordbox "OpenVPN password for $provider_value:" 10 70 3>&1 1>&2 2>&3 </dev/tty)" || true
      sed -i "s|^OPENVPN_USER=.*|OPENVPN_USER=${ovpn_user}|" .env
      sed -i "s|^OPENVPN_PASSWORD=.*|OPENVPN_PASSWORD=${ovpn_pass}|" .env
    else
      local wg_key
      wg_key="$(whiptail --passwordbox "WireGuard private key for $provider_value:" 10 70 3>&1 1>&2 2>&3 </dev/tty)" || true
      sed -i "s|^WIREGUARD_PRIVATE_KEY=.*|WIREGUARD_PRIVATE_KEY=${wg_key}|" .env
    fi
  fi

  log "Wrote .env -- edit it by hand afterward for anything optional (SMTP, Jellyfin, app URL)."
}

# Postgres only applies POSTGRES_PASSWORD from its own entrypoint on a first-ever start, when it
# initializes the data volume -- re-running generate_env (or hand-editing POSTGRES_PASSWORD in an
# existing .env) leaves an already-initialized volume on the *old* password, and every later
# start then fails SASL auth against the *new* one in .env. This is the exact fix confirmed by
# hand against a real deployment: bring postgres (and redis, so the rest of the stack has
# everything it depends_on) up on their own first, force postgres onto whatever .env currently
# says, then start everything else. Idempotent and harmless on a brand-new volume too, where the
# password already matches -- the ALTER USER is then just a no-op rewrite of the same value.
sync_postgres_password() {
  log "Starting postgres and redis first, to sync the database password with .env ..."
  docker compose up -d --wait postgres redis

  local pg_password
  pg_password="$(grep '^POSTGRES_PASSWORD=' .env | cut -d= -f2-)"
  if [ -z "$pg_password" ]; then
    err "POSTGRES_PASSWORD is empty in .env -- fix that before continuing."
    exit 1
  fi

  # :'pass' is psql's own safe-quoting substitution for a scripting variable -- handles any
  # quotes/special characters in the password correctly, unlike splicing it into the SQL text.
  # That substitution only happens for a script psql actually parses (-f), not for a -c command
  # string (confirmed directly -- -c passes ":'pass'" straight to Postgres as literal syntax, a
  # syntax error) -- so this reads the one-line script from stdin instead.
  echo "ALTER USER castrarium WITH PASSWORD :'pass';" |
    docker compose exec -T postgres psql -U castrarium -d castrarium -v pass="$pg_password" -f - >/dev/null
  log "Postgres password is in sync with .env."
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
    ensure_whiptail
    generate_env
    echo
    echo "Review .env (in $INSTALL_DIR) if you'd like, then re-run this script, or run:"
    echo "  docker compose up -d"
    exit 0
  fi

  if ! confirm "Start Castrarium now with 'docker compose up -d'? [Y/n] " "y"; then
    log "Not starting. Run 'docker compose pull && docker compose up -d' in $INSTALL_DIR when"
    log "you're ready."
    exit 0
  fi

  log "Pulling current images (ghcr.io/fouchger/castrarium and friends) ..."
  docker compose pull
  sync_postgres_password
  docker compose up -d
  log "Castrarium is starting. Check 'docker compose ps', and once healthy, open"
  log "http://localhost:${CASTRARIUM_HTTP_PORT:-6949} (sign in with Plex or a Jellyfin admin"
  log "account to create the first/admin account -- see deploy/docker/README.md)."
}

main "$@"
