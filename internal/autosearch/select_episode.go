package autosearch

import (
	"regexp"
	"strconv"

	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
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
// episode, or a season-pack release for this episode's season -- per issue
// #252's scope ("searches ... for a matching release (season-pack or
// single-episode)"). A release with no season/episode marker at all is
// rejected rather than guessed at. isPack tells selectBestEpisodeRelease
// which of the two it was, since only a single-episode release can
// actually import today (#289 -- mediaimport has no per-file extraction
// out of a season pack's directory yet).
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

// selectBestEpisodeRelease is selectBestRelease's episode-level
// counterpart: drop releases with a title mismatch, a season/episode
// mismatch, or a quality below the episode's series' quality profile
// cutoff, then take the highest-ranked survivor of each kind (size as a
// tiebreak within that kind). titleMatches is reused as-is from select.go
// -- it compares a plain title string against a release's name part,
// nothing movie-specific.
//
// A season pack is only returned when no single-episode candidate matches
// at all (#289): before this, the size tiebreak compared packs and
// single-episode releases directly, and a pack is almost always the
// larger file, so it routinely won even when an importable single-episode
// release was also available -- grabbing the pack instead meant the
// episode could never actually import (mediaimport.ErrMultiFileTorrent).
func selectBestEpisodeRelease(episode models.Episode, candidates []candidate) (candidate, bool) {
	cutoffRank := models.QualityRank(episode.QualityCutoff)

	var bestSingle, bestPack candidate
	bestSingleRank, bestPackRank := -1, -1
	foundSingle, foundPack := false, false
	for _, c := range candidates {
		if !titleMatches(episode.SeriesTitle, c.release.Title) {
			continue
		}
		matched, isPack := episodeMatches(episode.SeasonNumber, episode.EpisodeNumber, c.release.Title)
		if !matched {
			continue
		}
		rank := models.QualityRank(models.ParseQuality(c.release.Title))
		if rank < cutoffRank {
			continue
		}
		if isPack {
			if !foundPack || rank > bestPackRank || (rank == bestPackRank && c.release.Size > bestPack.release.Size) {
				bestPack, bestPackRank, foundPack = c, rank, true
			}
			continue
		}
		if !foundSingle || rank > bestSingleRank || (rank == bestSingleRank && c.release.Size > bestSingle.release.Size) {
			bestSingle, bestSingleRank, foundSingle = c, rank, true
		}
	}
	if foundSingle {
		return bestSingle, true
	}
	return bestPack, foundPack
}

// candidate is a release and the indexer it came from, for an episode search.
type candidate struct {
	release     indexers.Release
	indexerName string
}
