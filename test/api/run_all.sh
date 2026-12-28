#!/usr/bin/env bash
# Runs the whole API test suite against a live Castrarium instance.
# See test/README.md for setup and required environment variables.
#
#   CASTRARIUM_BASE_URL=http://192.168.30.102:5056 \
#   CASTRARIUM_API_KEY=... \
#   ./test/api/run_all.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "$SCRIPT_DIR/lib.sh"
for module in "$SCRIPT_DIR"/modules/*.sh; do
  # shellcheck source=/dev/null
  source "$module"
done

echo "Castrarium API test suite — run $RUN_ID against $BASE_URL" >&2
echo "Evidence: $EVIDENCE_DIR" >&2
echo >&2

test_health
test_users
test_discover
test_requests_blocklist
test_indexers
test_downloaders
test_movies
test_series
test_settings
test_frontend_support
test_media_management
test_connect
test_access

{
  echo "Castrarium API test suite — run $RUN_ID"
  echo "Base URL: $BASE_URL"
  echo "Destructive tests: $RUN_DESTRUCTIVE_TESTS"
  echo
  echo "PASS: $PASS_COUNT"
  echo "FAIL: $FAIL_COUNT"
  echo "SKIP: $SKIP_COUNT"
} | tee "$EVIDENCE_DIR/summary.txt" >&2

if [[ "$FAIL_COUNT" -gt 0 ]]; then
  exit 1
fi
