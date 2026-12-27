#!/usr/bin/env bash
#
# Castrarium — optional helper: mount SMB/CIFS network shares (a NAS) on
# this host so they can be registered as library Folders
# (Settings > Folders) and used by Library Import / Add Movie.
#
# Not run by install.sh and not required to use Castrarium — only useful
# if you want Root Folders to point at a real NAS instead of local disk.
# Mounting happens on the HOST; the app container only sees the result
# once it's bind-mounted in via docker-compose.yml's /data volume (see
# CASTRARIUM_HOST_DIR there) — this script does not touch Docker at all.
#
#   sudo ./scripts/setup-shared-drive.sh
#
# Prompts for everything it needs. Safe to re-run: an existing
# credentials file is never overwritten, and an fstab entry already
# present for a share is left alone.
#
# For scripted/non-interactive use, every prompt can be supplied as an
# environment variable instead:
#
#   NAS_HOST     The server to mount from, e.g. 192.168.1.10 or nas.local
#   NAS_SHARES   Space- or comma-separated share names, e.g. "movies tv"
#   MOUNT_ROOT   Local parent directory for mount points (default: /mnt)
#   MOUNT_UID    Local uid that should own the mounted files (default: 1000)
#   MOUNT_GID    Local gid that should own the mounted files (default: 1000)
#   NAS_USER     SMB username (only used if the credentials file is new)
#   NAS_PASS     SMB password (only used if the credentials file is new —
#                prefer the interactive prompt over this where possible,
#                since an environment variable can be read by anything
#                else running as the same user while this script runs)
#
# Example:
#   sudo NAS_HOST=192.168.1.10 NAS_SHARES="movies,tv" \
#     NAS_USER=myuser NAS_PASS=mypass ./scripts/setup-shared-drive.sh

set -euo pipefail

if [[ -t 1 ]]; then
  C_INFO=$'\033[36m'; C_OK=$'\033[32m'; C_WARN=$'\033[33m'; C_FAIL=$'\033[31m'; C_RESET=$'\033[0m'
else
  C_INFO=''; C_OK=''; C_WARN=''; C_FAIL=''; C_RESET=''
fi
info() { printf '%s==>%s %s\n' "$C_INFO" "$C_RESET" "$1"; }
ok()   { printf '%s  ok%s  %s\n' "$C_OK" "$C_RESET" "$1"; }
warn() { printf '%sWARN%s  %s\n' "$C_WARN" "$C_RESET" "$1"; }
fail() { printf '%sFAIL%s  %s\n' "$C_FAIL" "$C_RESET" "$1" >&2; exit 1; }

[[ "${EUID:-$(id -u)}" -eq 0 ]] || fail "Run with sudo: sudo $0"

echo "Castrarium — shared drive setup"
echo "================================"

# --- Install cifs-utils if missing -------------------------------------
# Without mount.cifs, `mount` silently falls back to a generic driver and
# fails with a misleading "cannot mount ... read-only" error instead of a
# clear "command not found" — so check for it explicitly rather than
# letting that confusing failure happen later.
if ! command -v mount.cifs >/dev/null 2>&1; then
  info "cifs-utils (mount.cifs) not found — installing..."
  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -qq && apt-get install -y cifs-utils
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y cifs-utils
  elif command -v yum >/dev/null 2>&1; then
    yum install -y cifs-utils
  elif command -v pacman >/dev/null 2>&1; then
    pacman -Sy --noconfirm cifs-utils
  elif command -v zypper >/dev/null 2>&1; then
    zypper install -y cifs-utils
  else
    fail "Could not detect a package manager to install cifs-utils. Install it manually (it provides mount.cifs) and re-run."
  fi
  ok "cifs-utils installed"
else
  ok "cifs-utils already installed"
fi

# --- Gather input --------------------------------------------------------
NAS_HOST="${NAS_HOST:-}"
if [[ -z "$NAS_HOST" ]]; then
  read -rp "NAS host or IP (e.g. 192.168.1.10 or nas.local): " NAS_HOST
fi
[[ -n "$NAS_HOST" ]] || fail "A NAS host is required."

NAS_SHARES_RAW="${NAS_SHARES:-}"
if [[ -z "$NAS_SHARES_RAW" ]]; then
  read -rp "Share name(s) on $NAS_HOST (space or comma separated): " NAS_SHARES_RAW
fi
[[ -n "$NAS_SHARES_RAW" ]] || fail "At least one share name is required."
# Split on commas and/or whitespace into an array.
IFS=', ' read -r -a RAW_SHARES <<< "$NAS_SHARES_RAW"
SHARES=()
for s in "${RAW_SHARES[@]}"; do
  [[ -n "$s" ]] && SHARES+=("$s")
done
[[ "${#SHARES[@]}" -gt 0 ]] || fail "At least one share name is required."

# Only prompt for these if they weren't already supplied via the
# environment, so a fully non-interactive run (all of NAS_HOST,
# NAS_SHARES, MOUNT_ROOT, MOUNT_UID, MOUNT_GID, NAS_USER and NAS_PASS set)
# never blocks waiting on stdin.
if [[ -z "${MOUNT_ROOT:-}" ]]; then
  read -rp "Local mount-point parent directory [/mnt]: " MOUNT_ROOT
fi
MOUNT_ROOT="${MOUNT_ROOT:-/mnt}"

if [[ -z "${MOUNT_UID:-}" ]]; then
  read -rp "Local uid to own the mounted files [1000]: " MOUNT_UID
fi
MOUNT_UID="${MOUNT_UID:-1000}"

if [[ -z "${MOUNT_GID:-}" ]]; then
  read -rp "Local gid to own the mounted files [1000]: " MOUNT_GID
fi
MOUNT_GID="${MOUNT_GID:-1000}"

# One credentials file per NAS host, so running this again for a second
# host (or a second batch of shares on the same host) doesn't collide
# with or overwrite the first.
SAFE_HOST="$(echo "$NAS_HOST" | tr -c 'A-Za-z0-9._-' '-')"
CRED_FILE="/etc/samba/credentials-${SAFE_HOST}"

if [[ -f "$CRED_FILE" ]]; then
  ok "$CRED_FILE already exists — leaving it as is."
else
  NAS_USER="${NAS_USER:-}"
  if [[ -z "$NAS_USER" ]]; then
    read -rp "SMB username for $NAS_HOST: " NAS_USER
  fi
  NAS_PASS="${NAS_PASS:-}"
  if [[ -z "$NAS_PASS" ]]; then
    read -rsp "SMB password for $NAS_USER: " NAS_PASS
    echo
  fi
  [[ -n "$NAS_USER" ]] || fail "A username is required to create $CRED_FILE."

  install -d -m 755 "$(dirname "$CRED_FILE")"
  umask 077
  {
    echo "username=$NAS_USER"
    echo "password=$NAS_PASS"
  } > "$CRED_FILE"
  chmod 600 "$CRED_FILE"
  chown root:root "$CRED_FILE"
  unset NAS_PASS
  ok "Wrote $CRED_FILE (mode 600, root-owned)"
fi

# --- Mount points and fstab entries --------------------------------------
MOUNTED_PATHS=()
for share in "${SHARES[@]}"; do
  mount_point="${MOUNT_ROOT%/}/${share}"
  mkdir -p "$mount_point"
  MOUNTED_PATHS+=("$mount_point")

  fstab_line="//${NAS_HOST}/${share} ${mount_point} cifs credentials=${CRED_FILE},uid=${MOUNT_UID},gid=${MOUNT_GID},iocharset=utf8,_netdev,nofail 0 0"
  if grep -qF "//${NAS_HOST}/${share} " /etc/fstab 2>/dev/null; then
    ok "fstab entry for ${share} already present, skipping"
  else
    echo "$fstab_line" >> /etc/fstab
    ok "Added fstab entry for ${share} -> ${mount_point}"
  fi
done

info "Mounting..."
mount -a

echo
echo "Mount status:"
ALL_OK=true
for mount_point in "${MOUNTED_PATHS[@]}"; do
  if mountpoint -q "$mount_point"; then
    ok "$mount_point"
  else
    warn "$mount_point did NOT mount — check: dmesg | tail -20"
    ALL_OK=false
  fi
done

echo
if [[ "$ALL_OK" == true ]]; then
  ok "All shares mounted."
else
  warn "One or more shares failed to mount — see above."
fi
info "To use these in Castrarium: mount the right host parent directory into the app container via docker-compose.yml's /data volume, then register the resulting in-container path(s) under Settings > Folders."
