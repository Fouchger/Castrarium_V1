#!/usr/bin/env sh
# Go tests with the race detector, as CI and test/unit.sh both run them. Fails
# when a test fails, when a test is skipped (a missing database or tool would
# otherwise pass unnoticed) or when total coverage drops below
# test/coverage-floor. Needs TEST_DATABASE_URL and ffmpeg.
set -eu
cd "$(dirname "$0")/.."

log=$(mktemp)
profile=$(mktemp)
trap 'rm -f "$log" "$profile"' EXIT

if ! CGO_ENABLED=1 go test -race -v -coverprofile="$profile" ./... >"$log" 2>&1; then
  cat "$log"
  exit 1
fi
grep -E '^ok|no test files' "$log" || true

if grep -q -- '--- SKIP' "$log"; then
  echo "Tests were skipped:" >&2
  grep -A3 -- '--- SKIP' "$log" >&2
  exit 1
fi

total=$(go tool cover -func="$profile" | awk '/^total:/ { sub("%", "", $3); print $3 }')
floor=$(tr -d '\r' < test/coverage-floor) # CRLF on a Windows checkout
echo "Total coverage: $total% (floor $floor%)"
if awk -v t="$total" -v f="$floor" 'BEGIN { exit !(t < f) }'; then
  echo "Coverage is below the floor in test/coverage-floor." >&2
  exit 1
fi
