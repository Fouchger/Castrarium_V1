// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/api/themoviedb/constants.ts, commit 66153957142510de2e3a79012322ae67f95c824a.
// Originally licensed under MIT. Ported/modified on 2026-12-19.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: IsAnime is a small shared helper over Castrarium's own Genre/keyword slice
// type -- upstream inlines the equivalent `keywords.results.some(keyword => keyword.id ===
// ANIME_KEYWORD_ID)` check separately at each of its own several call sites (server/routes/tv.ts,
// server/lib/overrideRules.ts, server/lib/scanners/*, server/subscriber/
// MediaRequestSubscriber.ts, and a couple of frontend components) instead of a shared helper.
package metadata

// AnimeKeywordID is TMDB's own keyword id for "Anime" -- the signal Seerr (and several of its own
// upstreams) uses to decide whether a TV series should route through Sonarr's anime-specific
// quality-profile/root-folder/language-profile/tag overrides rather than its normal ones (#298).
const AnimeKeywordID = 210024

// IsAnime reports whether any of a TV show's TMDB keywords is the Anime keyword.
func IsAnime(keywords []Genre) bool {
	for _, k := range keywords {
		if k.ID == AnimeKeywordID {
			return true
		}
	}
	return false
}
