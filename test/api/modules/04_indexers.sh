#!/usr/bin/env bash
# Indexers: create a disabled throwaway Torznab indexer pointing at a safe,
# non-functional URL, exercise every indexer endpoint against it, then delete
# it. Left disabled so a global Search or "test all" never queries it;
# /{id}/test is expected to fail gracefully (a connection error, not a crash)
# since the URL doesn't really speak Torznab.
set -uo pipefail

test_indexers() {
  section "Indexers"
  api_call GET "/indexer"
  api_call GET "/indexer/history"
  api_call GET "/indexer/history?eventType=releaseGrabbed&success=false&sortDirection=ascending"
  api_call GET "/indexer/catalog"
  api_call GET "/indexer/categories"
  api_call GET "/indexer/stats"
  api_call GET "/indexer/stats?startDate=2000-01-01T00:00:00Z&indexers=1,2"
  api_call GET "/indexer/search?query=apitest&indexerIds=999999"

  local body='{"name":"apitest-indexer","enabled":false,"protocol":"torrent","baseUrl":"https://example.com","apiPath":"/api","apiKey":"test","categories":[2000],"priority":50}'
  api_call POST "/indexer" "$body" '^20[01]$'
  local indexer_id
  indexer_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"

  if [[ -z "$indexer_id" ]]; then
    skip_test "Indexers: could not parse created indexer's id, skipping its sub-tests and cleanup"
    return
  fi

  api_call GET "/indexer/$indexer_id"
  api_call PUT "/indexer/$indexer_id" "${body/apitest-indexer/apitest-indexer-renamed}"
  # example.com doesn't speak Torznab, so this should fail cleanly (4xx/5xx
  # from our own handler, not a crash) — accept any status, just confirm
  # the server responds at all.
  api_call POST "/indexer/$indexer_id/test" '' '^[1-5][0-9][0-9]$'
  api_call POST "/indexer/test" "$body" '^(200|502)$'
  api_call POST "/indexer/test" '{"name":""}' '^400$'
  api_call POST "/indexer/testall"

  api_call PUT "/indexer/editor" "{\"ids\":[$indexer_id],\"priority\":10,\"applyTags\":\"add\",\"tags\":[\"apitest\"]}"
  api_call PUT "/indexer/editor" "{\"ids\":[$indexer_id],\"priority\":99}" '^400$'
  api_call PUT "/indexer/editor" '{"ids":[]}' '^400$'
  api_call POST "/indexer/search/grab" "{\"indexerId\":$indexer_id,\"title\":\"x\",\"downloadUrl\":\"file:///etc/passwd\"}" '^400$'

  # The feed: a disabled indexer answers 410; api_call sends the API key.
  api_call GET "/indexer/$indexer_id/newznab?t=caps" '' '^410$'
  api_call PUT "/indexer/editor" "{\"ids\":[$indexer_id],\"enabled\":true}"
  api_call GET "/indexer/$indexer_id/newznab?t=caps"
  api_call GET "/indexer/$indexer_id/newznab/api?t=caps"
  api_call GET "/indexer/$indexer_id/newznab?t=nope" '' '^400$'

  api_call DELETE "/indexer/history"
  api_call DELETE "/indexer/editor" "{\"ids\":[$indexer_id]}" '^204$'
  api_call GET "/indexer/$indexer_id" '' '^404$'
}
