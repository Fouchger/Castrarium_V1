FROM postgres:19-alpine AS postgres-client

# --- Frontend build -------------------------------------------------------
FROM node:20-alpine AS web-build
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml ./
RUN corepack enable && pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

# --- Go build ---------------------------------------------------------------
FROM golang:1.23-alpine AS go-build
WORKDIR /src
# The git commit this image was built from, baked into the binary itself
# (see internal/version) so Settings > Docker can tell whether dev has
# moved past it — unlike a version tag, this always matches what :dev or
# :latest actually contains, which is what install.sh pulls.
ARG COMMIT_SHA=local
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -ldflags "-X github.com/Fouchger/Castrarium/internal/version.CommitSHA=${COMMIT_SHA}" -o /out/castrarium ./cmd/server
RUN CGO_ENABLED=0 go build -ldflags "-X github.com/Fouchger/Castrarium/internal/version.CommitSHA=${COMMIT_SHA}" -o /out/castrarium-grabber ./cmd/grabber

# --- Grabber runtime (#386/#387) --------------------------------------------
# No frontend, no docker-cli: this is a plain Go API service (Torznab
# server, IRC client, cross-seed/share-limit engines), not a container
# manager like app — it never shells out to `docker compose` itself.
FROM alpine:3.20 AS grabber
RUN apk add --no-cache curl ca-certificates
WORKDIR /app
COPY --from=go-build /out/castrarium-grabber /usr/local/bin/castrarium-grabber
EXPOSE 7070
ENTRYPOINT ["/usr/local/bin/castrarium-grabber"]

# --- Runtime ----------------------------------------------------------------
FROM node:20-alpine
# ffmpeg is for ffprobe, which reads each movie file's media info.
# pg_dump and pg_restore must be at least as new as the server (postgres:19),
# and Alpine does not package 19 yet, so they come from the server's own image.
# docker-cli + the compose plugin let Settings > Downloaders (internal/
# dockerctl) run `docker compose up/stop/pull/restart` against the sibling
# gluetun/qbittorrent services over the mounted /var/run/docker.sock.
# ffmpeg is for ffprobe, which reads a video file's media info.
RUN apk add --no-cache docker-cli docker-cli-compose ffmpeg \
    zstd-libs lz4-libs krb5-libs libldap openssl
COPY --from=postgres-client /usr/local/bin/pg_dump /usr/local/bin/pg_restore /usr/local/bin/
COPY --from=postgres-client /usr/local/lib/libpq.so.5 /usr/local/lib/
WORKDIR /app

COPY --from=go-build /out/castrarium /usr/local/bin/castrarium

# Next.js standalone output: a minimal node_modules + server.js, plus the
# static assets and public folder it expects next to itself.
COPY --from=web-build /src/web/.next/standalone ./web
COPY --from=web-build /src/web/.next/static ./web/.next/static
COPY --from=web-build /src/web/public ./web/public

# Stays root (no USER switch): /var/run/docker.sock is normally root-owned
# on the host, and Settings > Downloaders needs to read/write it. Whoever
# can reach this app's admin settings already has the same power that
# mounting the socket grants — see docker-compose.yml's comment on it.
EXPOSE 5055
ENTRYPOINT ["/usr/local/bin/castrarium"]
