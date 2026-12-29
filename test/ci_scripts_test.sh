#!/usr/bin/env bash
# Tests .github/scripts, which decide what a pull request's CI run may skip and
# whether it passes (#789). Run by CI's "check" job; needs only bash.

set -euo pipefail
cd "$(dirname "$0")/.."

failed=0

changes() { # expected-docs_only expected-cfsolver path...
  local want="docs_only=$1 cfsolver=$2 " got
  shift 2
  got="$(printf '%s\n' "$@" | bash .github/scripts/ci-changes.sh | tr '\n' ' ')"
  [[ "$got" == "$want" ]] || { echo "FAIL changes [$*]: got $got"; failed=1; }
}

changes true false docs/backup.md README.md
changes true false THIRD_PARTY_LICENSES/radarr/NOTICE.md LICENSE .github/ISSUE_TEMPLATE/task.yml
changes true false cfsolver-py/README.md
changes false false docs/backup.md internal/db/db.go
changes false false web/src/i18n/locale/en.json
changes false false .github/workflows/docker.yml
changes false false install.sh
changes false true cfsolver-py/app/main.py
changes false true cfsolver-py/requirements.txt docs/a.md
changes false false ""

gate() { # pass|fail event docs_only check test smoke app
  local want="$1" got=pass
  EVENT="$2" DOCS_ONLY="$3" CHECK="$4" TEST="$5" SMOKE="$6" APP="$7" \
    bash .github/scripts/ci-gate.sh >/dev/null 2>&1 || got=fail
  [[ "$got" == "$want" ]] || { echo "FAIL gate [${*:2}]: got $got"; failed=1; }
}

gate pass push false success success success success
gate fail push false success success success skipped
gate fail push false success failure success success
gate pass pull_request false success success success skipped
gate fail pull_request false success failure success skipped
gate fail pull_request false success success cancelled skipped
gate fail pull_request false success skipped skipped skipped
gate pass pull_request true success skipped skipped skipped
gate fail pull_request true failure skipped skipped skipped
gate fail pull_request "" cancelled skipped skipped skipped
# Only a pull request may be documentation-only.
gate fail push true success skipped skipped skipped

[[ "$failed" == 0 ]] && echo PASS
exit "$failed"
