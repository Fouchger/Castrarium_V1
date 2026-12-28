#!/usr/bin/env bash
# Movies module: registers a throwaway Root Folder at /data if none exists
# yet (required before any movie can be added — see the handler's own
# error otherwise), adds a safe test movie, exercises monitor/quality
# profile/wanted/queue/history/calendar/collections/library-import, then
# removes everything it created, in dependency order (movie before root
# folder). A real grab (sending to qBittorrent) only runs with
# RUN_DESTRUCTIVE_TESTS=true.
set -uo pipefail

MOVIES_TEST_TMDB_ID=10378 # Big Buck Bunny
MOVIES_TEST_ROOT_FOLDER_PATH="/data"

test_movies() {
  section "Movies: Quality Profiles & Root Folders"
  api_call GET "/qualityprofile?type=movie"
  local quality_profiles_file="$LAST_BODY_FILE"

  api_call GET "/rootfolder"
  local root_folder_id created_root_folder=false
  root_folder_id="$(grep -o "\"id\":[0-9]*,\"path\":\"$MOVIES_TEST_ROOT_FOLDER_PATH\"" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"

  if [[ -z "$root_folder_id" ]]; then
    api_call POST "/rootfolder" "{\"path\":\"$MOVIES_TEST_ROOT_FOLDER_PATH\"}" '^(201|409)$'
    if [[ "$LAST_STATUS" == "201" ]]; then
      root_folder_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
      created_root_folder=true
    else
      api_call GET "/rootfolder"
      root_folder_id="$(grep -o "\"id\":[0-9]*,\"path\":\"$MOVIES_TEST_ROOT_FOLDER_PATH\"" "$LAST_BODY_FILE" | head -1 | grep -o '^"id":[0-9]*' | grep -o '[0-9]*')"
    fi
  fi

  if [[ -z "$root_folder_id" ]]; then
    skip_test "Movies: could not resolve a usable root folder, skipping the whole Movies module"
    return
  fi

  section "Movies: profiles"
  api_call GET "/qualityprofile/schema?type=movie"
  api_call GET "/qualityprofile/schema?type=nothing" "" '^400$'
  local schema
  schema="$(cat "$LAST_BODY_FILE" 2>/dev/null)"
  api_call POST "/qualityprofile" '{"mediaType":"movie","name":"apitest-empty","items":[]}' '^400$'
  local items='' q
  for q in Unknown SDTV DVD HDTV-720p WEBRip-720p WEBDL-720p Bluray-720p HDTV-1080p WEBRip-1080p WEBDL-1080p Bluray-1080p Remux-1080p HDTV-2160p WEBRip-2160p WEBDL-2160p Bluray-2160p Remux-2160p; do
    items+="{\"quality\":\"$q\",\"allowed\":true,\"minSize\":1,\"preferredSize\":20,\"maxSize\":100},"
  done
  local profile="{\"mediaType\":\"movie\",\"name\":\"apitest-profile\",\"upgradeAllowed\":true,\"cutoff\":\"Bluray-1080p\",\"items\":[${items%,}]}"
  api_call POST "/qualityprofile" "$profile" '^201$'
  local new_profile
  new_profile="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | grep -o '[0-9]*')"
  if [[ -n "$new_profile" ]]; then
    api_call POST "/qualityprofile" "$profile" '^409$'
    api_call PUT "/qualityprofile/$new_profile" "${profile/apitest-profile/apitest-renamed}"
    api_call DELETE "/qualityprofile/$new_profile" "" '^204$'
  fi

  api_call GET "/delayprofile?type=movie"
  api_call POST "/delayprofile" '{"mediaType":"movie","enableUsenet":true,"enableTorrent":true,"preferredProtocol":"torrent","torrentDelay":60,"tags":[]}' '^400$'
  api_call POST "/releaseprofile" '{"mediaType":"movie","name":"apitest","enabled":false,"required":[],"ignored":["/x26[45]/i"]}' '^201$'
  local release_profile
  release_profile="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | grep -o '[0-9]*')"
  if [[ -n "$release_profile" ]]; then
    api_call GET "/releaseprofile?type=movie"
    api_call DELETE "/releaseprofile/$release_profile" "" '^204$'
  fi

  section "Movies: library"
  api_call GET "/movies"
  # 409 means the title was in the library before this run; it is left alone.
  api_call POST "/movies" "{\"tmdbId\":$MOVIES_TEST_TMDB_ID,\"rootFolder\":\"$MOVIES_TEST_ROOT_FOLDER_PATH\"}" '^(20[01]|409)$'
  local movie_id=""
  if [[ "$LAST_STATUS" == "409" ]]; then
    skip_test "Movies: test title is already in the library (left untouched)"
  else
    movie_id="$(grep -o '"id":[0-9]*' "$LAST_BODY_FILE" | head -1 | grep -o '[0-9]*')"
  fi
  if [[ -n "$movie_id" ]]; then
    api_call PUT "/movies/$movie_id/monitor" '{"monitored":true}' '^(200|204)$'
    local profile_id
    profile_id="$(grep -o '"id":[0-9]*' "$quality_profiles_file" 2>/dev/null | head -1 | grep -o '[0-9]*')"
    if [[ -n "$profile_id" ]]; then
      api_call PUT "/movies/$movie_id/qualityprofile" "{\"qualityProfileId\":$profile_id}" '^(200|204)$'
    else
      skip_test "Movies: no quality profile found, skipping /qualityprofile assignment"
    fi

    if [[ "$RUN_DESTRUCTIVE_TESTS" == "true" ]] && gluetun_healthy; then
      api_call POST "/movies/$movie_id/grab" '{"downloadUrl":"magnet:?xt=urn:btih:0000000000000000000000000000000000000000&dn=apitest","title":"apitest-release","indexerName":"apitest"}'
    else
      skip_test "Movies: /grab (needs RUN_DESTRUCTIVE_TESTS=true and a healthy Gluetun)"
    fi
  else
    skip_test "Movies: could not parse added movie's id, skipping monitor/qualityprofile/grab"
  fi

  section "Movies: index, editor and commands"
  api_call GET "/movies/commands"
  api_call POST "/movies/commands" '{"name":"RssSync"}' '^202$'
  api_call POST "/movies/commands" '{"name":"Nope","movieIds":[1]}' '^400$'
  api_call PUT "/movies/editor" '{"movieIds":[]}' '^400$'
  api_call DELETE "/movies/editor" '{"movieIds":[]}' '^400$'
  api_call GET "/movies/999999" '' '^404$'
  api_call GET "/movies/999999/releases" '' '^404$'
  api_call POST "/history/failed/999999" '' '^404$'
  api_call POST "/history/failed/abc" '' '^400$'
  if [[ -n "$movie_id" ]]; then
    local ids="{\"movieIds\":[$movie_id]"
    api_call POST "/movies/commands" "{\"name\":\"RefreshMovie\",\"movieIds\":[$movie_id]}" '^202$'
    api_call POST "/movies/commands" "{\"name\":\"MoviesSearch\",\"movieIds\":[$movie_id]}" '^202$'
    api_call PUT "/movies/editor" "$ids,\"minimumAvailability\":\"released\"}" '^204$'
    api_call PUT "/movies/editor" "$ids,\"path\":\"/etc\",\"moveFiles\":true}" '^400$'
    api_call GET "/movies/rename?ids=$movie_id"
    api_call GET "/movies/$movie_id/folder"
    api_call GET "/settings/filesystem/browse?root=movies"
    api_call GET "/settings/filesystem/browse?root=movies&path=/etc" '' '^400$'
    api_call POST "/movies/commands" "{\"name\":\"RenameFiles\",\"movieIds\":[$movie_id]}" '^400$'
    api_call PUT "/movies/editor" "$ids,\"path\":\"/data\"}" '^400$'
    api_call GET "/movies/$movie_id"
    api_call GET "/movies/$movie_id/files"
    api_call GET "/movies/$movie_id/history"
    api_call GET "/movies/$movie_id/moviefiles"
    api_call GET "/movies/$movie_id/manualimport"
    api_call DELETE "/movies/$movie_id/moviefiles" '{"ids":[]}' '^400$'
    api_call POST "/movies/$movie_id/manualimport" '{"files":[{"relativePath":"../../etc/passwd"}]}' '^400$'
    api_call GET "/movies/fileoptions"
    api_call GET "/movies/commands/status"
    api_call GET "/movies/$movie_id/releases"
    api_call POST "/movies/$movie_id/releases" '{"guid":"none","indexerId":1}' '^404$'
    api_call POST "/movies/$movie_id/releases" '{}' '^400$'
  fi

  section "Movies: Wanted, Activity, Calendar, Collections"
  api_call GET "/wanted/missing"
  api_call GET "/wanted/cutoffunmet"
  api_call GET "/queue"
  api_call GET "/history"
  api_call GET "/calendar"
  api_call GET "/collections"
  api_call PUT "/collections" '{}' '^400$'
  api_call PUT "/collections/999999" '{"monitored":false}' '^404$'
  api_call POST "/movies/commands" '{"name":"RefreshCollections"}' '^202$'

  section "Movies: Library Import"
  api_call GET "/libraryimport/folders"
  api_call GET "/libraryimport/lookup?term=The%20Matrix%20(1999)"
  api_call POST "/libraryimport" '{"items":[]}'

  section "Movies: cleanup"
  if [[ -n "${movie_id:-}" ]]; then
    api_call DELETE "/movies/$movie_id" '' '^20[04]$'
  fi
  if [[ "$created_root_folder" == "true" ]]; then
    api_call DELETE "/rootfolder/$root_folder_id" '' '^20[04]$'
  fi
}
