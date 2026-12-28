package autosearch

import (
	"regexp"
	"strconv"
)

var (
	// seasonEpisodePattern matches a single-episode release's own SxxEyy
	// marker, same convention internal/httpapi's episodeFilePattern (for
	// Library Import) and series_library_import_handlers.go use.
	seasonEpisodePattern = regexp.MustCompile(`(?i)s(\d{1,2})e(\d{1,3})`)

	// seasonPackPattern matches a whole-season release's own "Sxx" marker
	// (e.g. "Show.Name.S05.COMPLETE.1080p...") -- checked only once
	// seasonEpisodePattern has already failed to match, so a release that
	// does carry an explicit episode number is never miscounted as a pack.
	seasonPackPattern = regexp.MustCompile(`(?i)\bs(?:eason)?\.?\s?(\d{1,2})\b`)
)

// episodeMatches accepts either a single-episode release naming this exact
// episode, or a season-pack release for this episode's season (#252). A
// release with no season/episode marker at all is rejected rather than
// guessed at.
func episodeMatches(seasonNumber, episodeNumber int, releaseTitle string) (matched, isPack bool) {
	if m := seasonEpisodePattern.FindStringSubmatch(releaseTitle); m != nil {
		s, _ := strconv.Atoi(m[1])
		e, _ := strconv.Atoi(m[2])
		return s == seasonNumber && e == episodeNumber, false
	}
	if m := seasonPackPattern.FindStringSubmatch(releaseTitle); m != nil {
		s, _ := strconv.Atoi(m[1])
		return s == seasonNumber, true
	}
	return false, false
}
