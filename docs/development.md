# Development guide

## Branches and issues

Every change needs an issue. Branch from `dev`, never commit to `dev` or
`main`, open the PR against `dev`, and keep the
[project board](https://github.com/users/Fouchger/projects/11) current. See
[CONTRIBUTING](../CONTRIBUTING.md).

## Run locally

```bash
docker compose up -d --build            # app on http://localhost:5056
docker compose --profile downloaders up -d   # adds Gluetun and qBittorrent
```

A checkout run this way uses the same container names as an installed stack on
the same host, so do not run both. To experiment without touching a real
install, use `test/api/run_isolated.sh`.

Toolchain versions: Go 1.23, Node 20, pnpm.

## Before opening a PR

```bash
./test/unit.sh
./test/api/run_isolated.sh
./test/api/run_isolated.sh ui
```

CI also runs go vet/test and a frontend typecheck on every PR, but the
isolated and live-instance suites above still need to be run by hand.
Details in [test/README](../test/README.md).

## Conventions

- Follow the [target architecture](design/target-architecture.md): the look is Sonarr 5 in purple; behaviour and
  URLs match the source application that owns the page. A new frontend
  link or API call needs a page or route that answers it.
- A migration is a new numbered file in `internal/db/migrations`; never edit
  an applied one.
- A new API route goes in `internal/httpapi/server.go` with explicit
  permission middleware.
- A new UI string needs an entry in `web/src/i18n/locale/en.json`.
- A new page is added to `test/ui/specs/all-pages.spec.ts`.
- Keep this guide, [architecture](architecture.md) and the wiki current with
  the change.
