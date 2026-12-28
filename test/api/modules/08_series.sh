#!/usr/bin/env bash
# Series module, phases 1-3 (see issues #250, #251, #252): registers a
# throwaway Root Folder at /data if none exists yet (same precondition as
# Movies), adds a safe test series, exercises monitor/quality profile, the
# episode-level Wanted/Calendar/Library Import endpoints #251 added, and
# #252's episode grab (gated the same way as Movies' own grab test -- a
# real grab only runs with RUN_DESTRUCTIVE_TESTS=true). Queue/History are
# shared with Movies and already exercised by 06_movies.sh.
set -uo pipefail

SERIES_TEST_TMDB_ID=33050 # Pioneer One (Creative Commons-licensed)
SERIES_TEST_ROOT_FOLDER_PATH="/data"

test_series() {
  section "Series: Quality Profiles & Root Folders"
  api_call GET "/qualityprofile?type=series"
  local quality_profiles_file="$LAST_BODY_FILE"

  api_call GET "/rootfolder"
  local root_folder_id created_root_folder=false
  root_folder_id="$(grep -o "\"id\":[0-9]*,\"path\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"

  if [[ -z "$root_folder_id" ]]; then
    api_call POST "/rootfolder" "{\"path\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"}" '^(201|409)$'
    if [[ "$LAST_STATUS" == "201" ]]; then
      root_folder_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
      created_root_folder=true
    else
      api_call GET "/rootfolder"
      root_folder_id="$(grep -o "\"id\":[0-9]*,\"path\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"
    fi
  fi

  if [[ -z "$root_folder_id" ]]; then
    skip_test "Series: could not resolve a usable root folder, skipping the whole Series module"
    return
  fi

  section "Series: library"
  api_call GET "/series"
  api_call POST "/series" "{\"tmdbId\":$SERIES_TEST_TMDB_ID,\"rootFolder\":\"$SERIES_TEST_ROOT_FOLDER_PATH\"}" '^(20[01]|409)$'
  local series_id=""
  if [[ "$LAST_STATUS" == "409" ]]; then
    skip_test "Series: test title is already in the library (left untouched)"
  else
    series_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
  fi
  if [[ -n "$series_id" ]]; then
    api_call PUT "/series/$series_id/monitor" '{"monitored":true}' '^(200|204)$'
    local profile_id
    profile_id="$(grep -o '"id":[0-9]*' "$quality_profiles_file" 2>/dev/null | head -1 | grep -o '[0-9]*')"
    if [[ -n "$profile_id" ]]; then
      api_call PUT "/series/$series_id/qualityprofile" "{\"qualityProfileId\":$profile_id}" '^(200|204)$'
    else
      skip_test "Series: no quality profile found, skipping /qualityprofile assignment"
    fi
  else
    skip_test "Series: could not parse added series' id, skipping monitor/qualityprofile"
  fi

  section "Series: Wanted, Calendar"
  api_call GET "/wanted/episodes/missing"
  local missing_episodes_file="$LAST_BODY_FILE"
  api_call GET "/wanted/episodes/cutoffunmet"
  api_call GET "/calendar"

  if [[ -n "${series_id:-}" ]]; then
    local episode_id
    episode_id="$(grep -o '{[^}]*"seriesId":'"$series_id"'[^}]*}' "$missing_episodes_file" 2>/dev/null | head -1 | grep -o '"id":[0-9]*' | head -1 | grep -o '[0-9]*')"
    if [[ -n "$episode_id" && "$RUN_DESTRUCTIVE_TESTS" == "true" ]] && gluetun_healthy; then
      api_call POST "/series/episodes/$episode_id/grab" '{"downloadUrl":"magnet:?xt=urn:btih:0000000000000000000000000000000000000000&dn=apitest","title":"apitest-release","indexerName":"apitest"}'
    else
      skip_test "Series: /episodes/grab (needs RUN_DESTRUCTIVE_TESTS=true and a healthy Gluetun)"
    fi
  else
    skip_test "Series: could not resolve a missing episode, skipping /episodes/grab"
  fi

  section "Series: Library Import"
  api_call GET "/libraryimport/series/folders"
  api_call GET "/libraryimport/series/lookup?term=Pioneer%20One"
  api_call POST "/libraryimport/series/scan" '' '^202$'
  api_call GET "/libraryimport/series/scan"
  api_call POST "/libraryimport/series" '{"items":[]}'

  section "Series: index, editor and commands"
  api_call GET "/tag"
  api_call POST "/tag" '{"label":"ApiTest"}'
  local tag_id
  tag_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
  api_call GET "/series/commands"
  api_call POST "/series/commands" '{"name":"RssSync"}' '^202$'
  api_call POST "/series/commands" '{"name":"Nope","seriesIds":[1]}' '^400$'
  api_call PUT "/series/editor" '{"seriesIds":[]}' '^400$'
  api_call DELETE "/series/editor" '{"seriesIds":[]}' '^400$'
  api_call POST "/series/monitor" '{"seriesIds":[],"monitor":"all"}' '^400$'
  if [[ -n "${series_id:-}" ]]; then
    local ids="{\"seriesIds\":[$series_id]"
    api_call POST "/series/commands" "{\"name\":\"RefreshSeries\",\"seriesIds\":[$series_id]}" '^202$'
    api_call POST "/series/commands" "{\"name\":\"SeriesSearch\",\"seriesIds\":[$series_id]}" '^202$'
    api_call PUT "/series/editor" "$ids,\"monitorNewItems\":\"none\",\"seriesType\":\"standard\",\"tags\":[${tag_id:-1}],\"applyTags\":\"add\"}" '^204$'
    api_call PUT "/series/editor" "$ids,\"path\":\"/etc\",\"moveFiles\":true}" '^400$'
    api_call POST "/series/monitor" "$ids,\"monitor\":\"future\"}" '^204$'
    api_call GET "/series/rename?ids=$series_id"
    api_call GET "/series/$series_id"
    api_call GET "/series/$series_id/episodes"
    api_call GET "/series/$series_id/episodes/999999/file" '' '^404$'
    api_call GET "/series/$series_id/history"
    api_call GET "/series/rename?ids=$series_id&season=1"
    api_call PUT "/series/$series_id/season/1/monitor" '{"monitored":true}' '^204$'
    api_call PUT "/series/$series_id/season/999/monitor" '{"monitored":true}' '^404$'
    api_call PUT "/series/episodes/monitor" '{"episodeIds":[]}' '^400$'
    api_call DELETE "/series/$series_id/episodefiles" '{"episodeIds":[]}' '^400$'
    api_call GET "/series/999999" '' '^404$'
    api_call GET "/series"
  fi

  section "Series: cleanup"
  if [[ -n "${series_id:-}" ]]; then
    api_call DELETE "/series/$series_id" '' '^20[04]$'
  fi
  if [[ "$created_root_folder" == "true" ]]; then
    api_call DELETE "/rootfolder/$root_folder_id" '' '^20[04]$'
  fi
}
