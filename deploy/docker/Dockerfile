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
# timestamps regardless of the host's configured timezone.
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S castrarium && adduser -S castrarium -G castrarium

WORKDIR /app
COPY --from=backend /out/castrarium ./castrarium
# AGENTS.md section 7: LICENSE, NOTICE.md and THIRD_PARTY_LICENSES/ must ship inside the
# distributed image filesystem, not be left behind in the source repo only.
COPY LICENSE NOTICE.md ./
COPY THIRD_PARTY_LICENSES/ ./THIRD_PARTY_LICENSES/

USER castrarium
EXPOSE 6949
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD wget -q -O- http://localhost:6949/healthz || exit 1

ENTRYPOINT ["./castrarium"]
