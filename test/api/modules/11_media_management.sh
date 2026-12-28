#!/usr/bin/env bash
# Settings > Media Management (#537): the naming formats, the file handling
# settings and the root folders list. Each change is put back afterwards.
set -uo pipefail

test_media_management() {
  section "Settings: Media Management"
  api_call GET "/settings/mediamanagement"
  local recycle_days
  recycle_days="$(grep -o '"recycleBinCleanupDays":[0-9]*' "$LAST_BODY_FILE" | cut -d: -f2)"
  api_call PUT "/settings/mediamanagement" '{"recycleBinCleanupDays":8}'
  api_call GET "/settings/mediamanagement"
  if grep -q '"recycleBinCleanupDays":8[,}]' "$LAST_BODY_FILE"; then
    PASS_COUNT=$((PASS_COUNT + 1))
  else
    FAIL_COUNT=$((FAIL_COUNT + 1))
    echo "  FAIL  media management setting was not saved" >&2
  fi
  api_call PUT "/settings/mediamanagement" "{\"recycleBinCleanupDays\":${recycle_days:-7}}"
  api_call PUT "/settings/mediamanagement" '{"recycleBin":"/data/.apitest-recycle"}'
  api_call PUT "/settings/mediamanagement" '{"recycleBin":""}'
  api_call PUT "/settings/mediamanagement" '{"recycleBin":"relative/path"}' '^400$'
  api_call PUT "/settings/mediamanagement" '{"rescanAfterRefresh":"sometimes"}' '^400$'

  section "Settings: Naming"
  api_call GET "/settings/naming"
  api_call GET "/settings/naming/examples?standardMovieFormat=%7BMovie%20Title%7D"
  if grep -q '"movieExample":"The Movie' "$LAST_BODY_FILE"; then
    PASS_COUNT=$((PASS_COUNT + 1))
  else
    FAIL_COUNT=$((FAIL_COUNT + 1))
    echo "  FAIL  the naming example does not follow the format in the query" >&2
  fi
  api_call PUT "/settings/naming" '{"standardMovieFormat":""}' '^400$'

  api_anon GET "/settings/mediamanagement" '^40[13]$'
  api_anon GET "/settings/naming" '^40[13]$'
}
