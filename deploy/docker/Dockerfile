# Multi-stage build for Castrarium's production image (#41). Three stages: build the frontend,
# build the Go binary against the frontend's real output (not the committed placeholder --
# see docs/adr/0001-frontend-stack-and-serving.md), then assemble a minimal runtime image with
# no build toolchain in the final layer.
#
# Build from the repo root: `docker build -f deploy/docker/Dockerfile -t castrarium .`

# ---- frontend ----
FROM node:22-alpine AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- backend ----
FROM golang:1.27-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Overwrite the committed placeholder with the frontend stage's real build output before
# `go build` runs go:embed (web/embed.go) -- this is the one step the dev-mode `go build` never
# needs, and the reason this Dockerfile can't just run a plain `go build` from a checkout.
COPY --from=frontend /src/web/dist ./web/dist
# CASTRARIUM_VERSION is the real git tag/sha, passed by CI (.github/workflows/ci.yml, the same
# derivation the image's own tags already use) via --build-arg -- "dev" is only for a manual
# `docker build` with no build-arg given. Baked in via -X so GET /settings/about (#125) reports
# the actual running build, not a guess.
ARG CASTRARIUM_VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${CASTRARIUM_VERSION}" -o /out/castrarium ./cmd/castrarium

# ---- runtime ----
FROM alpine:3.22 AS runtime
# ca-certificates: outbound HTTPS to TMDB/Plex/TVDB/etc. tzdata: correct local-time log
# timestamps regardless of the host's configured timezone. zstd-libs/lz4-libs/libldap/krb5-libs:
# shared-library dependencies of the pg_dump/pg_restore binaries copied in below -- found by
# actually running the copied binaries and fixing each "Error loading shared library" in turn,
# not guessed up front. su-exec: entrypoint.sh's privilege-drop, see its own comment.
RUN apk add --no-cache ca-certificates tzdata zstd-libs lz4-libs libldap krb5-libs su-exec && \
    addgroup -S castrarium && adduser -S castrarium -G castrarium

# #199: pg_dump/pg_restore for Settings -> Backup. Copied from the official image for the exact
# Postgres version this project runs (postgres:19.0-alpine3.25, #116) rather than installed from
# Alpine's own package repo -- confirmed live that matters: Alpine 3.22's own postgresql*-client
# package only reaches v17, and v17's pg_dump hard-refuses against a real v19 server ("aborting
# because of server version mismatch"), it's not a soft warning. Bump this alongside any future
# Postgres server version bump (#116-style), not independently -- client/server must match.
COPY --from=postgres:19.0-alpine3.25 /usr/local/bin/pg_dump /usr/local/bin/pg_dump
COPY --from=postgres:19.0-alpine3.25 /usr/local/bin/pg_restore /usr/local/bin/pg_restore
COPY --from=postgres:19.0-alpine3.25 /usr/local/lib/ /usr/local/lib/

WORKDIR /app
COPY --from=backend /out/castrarium ./castrarium
# AGENTS.md section 7: LICENSE, NOTICE.md and THIRD_PARTY_LICENSES/ must ship inside the
# distributed image filesystem, not be left behind in the source repo only.
COPY LICENSE NOTICE.md ./
COPY THIRD_PARTY_LICENSES/ ./THIRD_PARTY_LICENSES/

# #199: Settings -> Backup's storage -- the first persistent volume Castrarium's own container
# has (Postgres/Redis already have their own, #32/#114). This chown only covers the fresh,
# empty-image case; the real bind mount that gets layered over it in production has the host
# directory's own ownership instead, which is exactly what entrypoint.sh fixes at every
# container start, not just image build.
RUN mkdir -p /appbackup && chown castrarium:castrarium /appbackup

COPY deploy/docker/entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

# Deliberately stays root here -- entrypoint.sh itself does `USER castrarium`'s job (via
# su-exec, after fixing /appbackup's bind-mount ownership); the castrarium *process* still never
# runs as root, only this container's PID 1 does, briefly, before exec'ing into it.
EXPOSE 6949
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD wget -q -O- http://localhost:6949/healthz || exit 1

ENTRYPOINT ["/entrypoint.sh"]
CMD ["./castrarium"]
