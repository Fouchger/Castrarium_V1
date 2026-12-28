#!/usr/bin/env bash
# Decides the required "build" check. GitHub counts a skipped job as passing,
# so every job's result is checked here (#560): a job may be skipped only where
# the workflow means to skip it.
#
# Reads EVENT, DOCS_ONLY and the results CHECK, TEST, SMOKE and APP.

set -euo pipefail

require() { # job result wanted
  echo "$1: $2"
  [[ "$2" == "$3" ]] || { echo "::error::$1 is '$2', expected '$3'"; exit 1; }
}

require check "$CHECK" success
if [[ "$EVENT" == pull_request && "$DOCS_ONLY" == true ]]; then
  require test "$TEST" skipped
  require smoke "$SMOKE" skipped
  require build-app "$APP" skipped
else
  require test "$TEST" success
  require smoke "$SMOKE" success
  # Pull requests push nothing; the smoke test has already built the image.
  if [[ "$EVENT" == pull_request ]]; then
    require build-app "$APP" skipped
  else
    require build-app "$APP" success
  fi
fi
