// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/subscriber/MediaRequestSubscriber.ts (sendToSonarr's isAnime branch-selection), commit
// 66153957142510de2e3a79012322ae67f95c824a. Originally licensed under MIT.
// Ported/modified on 2026-12-19. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: extracted into its own pure function over Castrarium's db.SonarrServer, rather
// than inlined into sendToSonarr, so it can be unit-tested without a live Service/Sonarr client
// (#298's own acceptance criterion).
package requests

import "github.com/Fouchger/Castrarium/internal/db"

// resolveSonarrAnimeOverrides computes the effective quality profile, root folder, language
// profile, series type and base tags for a Sonarr grab -- each anime-specific field on server
// falls back to its normal counterpart when unset, exactly upstream's own
// `isAnime ? sonarrSettings.activeAnimeDirectory : ...` pattern. The caller (sendSeriesToSonarr)
// layers any per-request override and the resolved requester tag on top of what this returns.
func resolveSonarrAnimeOverrides(server *db.SonarrServer, isAnime bool) (profileID int64, languageProfileID *int64, rootFolder, seriesType string, tags []int64) {
	profileID = server.QualityProfileID
	languageProfileID = server.LanguageProfileID
	rootFolder = server.RootFolder
	seriesType = server.SeriesType
	tags = server.Tags

	if !isAnime {
		return
	}

	if server.ActiveAnimeProfileID != nil {
		profileID = *server.ActiveAnimeProfileID
	}
	if server.ActiveAnimeLanguageProfileID != nil {
		languageProfileID = server.ActiveAnimeLanguageProfileID
	}
	if server.ActiveAnimeDirectory != nil && *server.ActiveAnimeDirectory != "" {
		rootFolder = *server.ActiveAnimeDirectory
	}
	if server.AnimeSeriesType != "" {
		seriesType = server.AnimeSeriesType
	}
	tags = server.AnimeTags
	return
}
