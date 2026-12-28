package release

// Ported from Sonarr (f8e9c8e) and Radarr (1652275): src/NzbDrone.Core/Parser/ReleaseGroupParser.cs

import (
	"strconv"
	"strings"
)

type groupSource struct {
	extensions                          map[string]string
	preSubstitution                     []*replacer
	websitePrefix, torrentSuffix, clean *replacer
	anime, invalid, group               *rx
	exceptions                          []*rx // in the order each source tries them
}

var seriesGroups = groupSource{
	seriesExtensions, sonarrParserCommonPreSubstitutionRegex,
	sonarrParserCommonWebsitePrefixRegex, sonarrParserCommonCleanTorrentSuffixRegex,
	sonarrReleaseGroupCleanReleaseGroupRegex,
	sonarrReleaseGroupAnimeReleaseGroupRegex, sonarrReleaseGroupInvalidReleaseGroupRegex,
	sonarrReleaseGroupReleaseGroupRegex,
	[]*rx{sonarrReleaseGroupExceptionReleaseGroupRegex, sonarrReleaseGroupExceptionReleaseGroupRegexExact},
}

var movieGroups = groupSource{
	movieExtensions, radarrParserCommonPreSubstitutionRegex,
	radarrParserCommonWebsitePrefixRegex, radarrParserCommonCleanTorrentSuffixRegex,
	radarrReleaseGroupCleanReleaseGroupRegex,
	radarrReleaseGroupAnimeReleaseGroupRegex, radarrReleaseGroupInvalidReleaseGroupRegex,
	radarrReleaseGroupReleaseGroupRegex,
	[]*rx{radarrReleaseGroupExceptionReleaseGroupRegexExact, radarrReleaseGroupExceptionReleaseGroupRegex},
}

// SeriesReleaseGroup is the release group Sonarr reads in a title, or "".
func SeriesReleaseGroup(title string) string {
	return guard("", func() string { return seriesGroups.parse(cut(title)) })
}

// MovieReleaseGroup is the release group Radarr reads in a title, or "".
func MovieReleaseGroup(title string) string {
	return guard("", func() string { return movieGroups.parse(cut(title)) })
}

func (s groupSource) parse(title string) string {
	title = removeFileExtension(strings.TrimSpace(title), s.extensions)
	for _, r := range s.preSubstitution {
		if r.tryReplace(&title) {
			break
		}
	}
	title = s.websitePrefix.replace(title)
	title = s.torrentSuffix.replace(title)
	if m, ok := s.anime.find(title); ok {
		return m.group("subgroup")
	}
	title = s.clean.replace(title)
	for _, re := range s.exceptions {
		if m, ok := re.last(title); ok {
			return m.group("releasegroup")
		}
	}
	m, ok := s.group.last(title)
	if !ok {
		return ""
	}
	group := m.group("releasegroup")
	if _, err := strconv.Atoi(group); err == nil || s.invalid.is(group) {
		return ""
	}
	return group
}
