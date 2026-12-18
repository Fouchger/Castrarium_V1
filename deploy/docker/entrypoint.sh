#!/bin/sh
# #199: the castrarium process runs as a non-root user (good practice), but the host directory
# bind-mounted onto /appbackup is owned by whatever UID created it on the host, which won't
# generally match that user's UID inside the container -- found as a real "permission denied"
# writing a backup when this was first tested against an actual bind mount, not assumed up
# front. Same fix Postgres/Redis's own official images use for their own bind mounts: start as
# root just long enough to fix ownership, then drop to the unprivileged user via su-exec before
# ever running the real binary -- the castrarium process itself never runs as root.
set -e

if [ -d /appbackup ]; then
    chown -R castrarium:castrarium /appbackup
fi

exec su-exec castrarium "$@"
