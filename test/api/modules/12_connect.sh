#!/usr/bin/env bash
# Settings > Connect (#541): connections are added, edited, tested and
# removed, and their secrets never come back.
set -uo pipefail

expect_body() {
  local want="$1" what="$2"
  if grep -q -- "$want" "$LAST_BODY_FILE"; then
    PASS_COUNT=$((PASS_COUNT + 1))
  else
    FAIL_COUNT=$((FAIL_COUNT + 1))
    echo "  FAIL  $what" >&2
  fi
}

test_connect() {
  section "Settings: Connect"
  api_anon GET "/settings/connect" '^40[13]$'
  api_call GET "/settings/connect/schema"
  expect_body '"implementation":"PlexServer"' "the schema lists Plex"
  api_call POST "/settings/connect" \
    '{"name":"apitest hook","implementation":"Webhook","series":true,"triggers":["onGrab","nonsense"],"settings":{"url":"http://127.0.0.1:1/apitest-secret"}}' '^201$'
  local id
  id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | cut -d: -f2)"
  expect_body '"url":"\*\*\*\*\*\*\*\*"' "the address is masked"
  expect_body '"triggers":\["onGrab"\]' "unknown triggers are dropped"
  api_call PUT "/settings/connect/${id}" \
    '{"name":"apitest renamed","implementation":"Webhook","movies":true,"triggers":["onRename"],"settings":{"url":"********"}}'
  api_call GET "/settings/connect"
  expect_body 'apitest renamed' "the change was saved"
  if grep -q 'apitest-secret' "$LAST_BODY_FILE"; then
    FAIL_COUNT=$((FAIL_COUNT + 1))
    echo "  FAIL  a secret was returned" >&2
  else
    PASS_COUNT=$((PASS_COUNT + 1))
  fi
  # Nothing listens there, so the test says why, without the secret.
  api_call POST "/settings/connect/test" \
    "{\"id\":${id},\"name\":\"apitest\",\"implementation\":\"Webhook\",\"movies\":true,\"settings\":{\"url\":\"********\"}}" '^400$'
  expect_body 'unable to connect' "the test reports the reason"
  api_call POST "/settings/connect" '{"name":"","implementation":"Webhook"}' '^400$'
  api_call POST "/settings/connect" '{"name":"x","implementation":"Nope","movies":true}' '^400$'
  api_call DELETE "/settings/connect/${id}" '' '^204$'
  api_call DELETE "/settings/connect/${id}" '' '^404$'
}

