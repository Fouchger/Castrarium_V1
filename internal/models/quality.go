package models

import (
	"regexp"
	"strings"
)

// QualityLadder is a fixed, worst-to-best ordering of the quality labels
// this app recognizes (the same labels Castrarium's Plex scan already
// surfaces, e.g. "Bluray-2160p", "WEBDL-1080p" — see internal/plexsync).
// A Quality Profile's cutoff, and a movie's own file quality, are always
// one of these. "Unknown" ranks below everything, including no file at all
// being worse than any known quality.
// QualityUnknown is QualityLadder's own bottom rung, named for callers
// that want to default to it without repeating the string literal.
const QualityUnknown = "Unknown"

var QualityLadder = []string{
	QualityUnknown,
	"SDTV",
	"DVD",
	"HDTV-720p",
	"WEBRip-720p",
	"WEBDL-720p",
	"Bluray-720p",
	"HDTV-1080p",
	"WEBRip-1080p",
	"WEBDL-1080p",
	"Bluray-1080p",
	"Remux-1080p",
	"HDTV-2160p",
	"WEBRip-2160p",
	"WEBDL-2160p",
	"Bluray-2160p",
	"Remux-2160p",
}

// QualityRank returns quality's position in QualityLadder (higher is
// better), or 0 ("Unknown") if it isn't recognized.
func QualityRank(quality string) int {
	for i, q := range QualityLadder {
		if strings.EqualFold(q, quality) {
			return i
		}
	}
	return 0
}

// tagPattern matches any of tags as a whole word. Release names separate
// tags with ".", " ", "-", "_" or brackets, so a word is whatever is bounded
// by non-alphanumeric characters.
func tagPattern(tags string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:` + tags + `)(?:$|[^a-z0-9])`)
}

var (
	res2160Tag = tagPattern(`2160[pi]`)
	res1080Tag = tagPattern(`1080[pi]`)
	res720Tag  = tagPattern(`720p`)
	resSDTag   = tagPattern(`480[pi]|576[pi]`)
	// uhdTag only decides the resolution when no explicit one is present:
	// "UHD.BluRay.1080p" is a 1080p encode of a UHD disc.
	uhdTag = tagPattern(`4k|uhd`)

	remuxTag  = tagPattern(`(?:bd)?remux`)
	blurayTag = tagPattern(`blu-?ray(?:rip)?|bd-?rip|br-?rip|bd-?remux|hd-?dvd`)
	webdlTag  = tagPattern(`web[-. _]?dl(?:rip)?`)
	webripTag = tagPattern(`web[-. _]?rip`)
	hdtvTag   = tagPattern(`hdtv`)
	sdtvTag   = tagPattern(`sdtv|pdtv|dsr|tvrip`)
	dvdTag    = tagPattern(`dvd(?:-?rip|-?r|5|9)?`)
	webTag    = tagPattern(`web`)

	// nameMarker is a year or season/episode number: whatever precedes it is
	// the title, where "Web" is a word rather than a source.
	nameMarker = tagPattern(`(?:19|20)\d{2}|s\d{1,2}(?:e\d{1,3})?`)
)

// parseResolution returns "2160p", "1080p", "720p", "SD", or "" if title
// names no resolution.
func parseResolution(title string) string {
	switch {
	case res2160Tag.MatchString(title):
		return "2160p"
	case res1080Tag.MatchString(title):
		return "1080p"
	case res720Tag.MatchString(title):
		return "720p"
	case resSDTag.MatchString(title):
		return "SD"
	case uhdTag.MatchString(title):
		return "2160p"
	}
	return ""
}

// hasBareWebTag reports whether title carries "WEB" as a source tag (e.g.
// "1080p.WEB.h264"), ignoring a "Web" that belongs to the title itself.
func hasBareWebTag(title string) bool {
	locs := webTag.FindAllStringIndex(title, -1)
	if locs == nil {
		return false
	}
	// The tags follow the title, so only the last "web" can be the source.
	// end-1 keeps the separator after it for nameMarker to match on.
	end := locs[len(locs)-1][1]
	return !nameMarker.MatchString(title[end-1:])
}

// parseSource returns "Remux", "Bluray", "WEBDL", "WEBRip", "HDTV", "SDTV",
// "DVD", or "" if title names no source.
func parseSource(title string) string {
	switch {
	case blurayTag.MatchString(title):
		if remuxTag.MatchString(title) {
			return "Remux"
		}
		return "Bluray"
	case dvdTag.MatchString(title):
		return "DVD"
	case remuxTag.MatchString(title):
		return "Remux"
	case webdlTag.MatchString(title):
		return "WEBDL"
	case webripTag.MatchString(title):
		return "WEBRip"
	case hdtvTag.MatchString(title):
		return "HDTV"
	case sdtvTag.MatchString(title):
		return "SDTV"
	case hasBareWebTag(title):
		return "WEBDL"
	}
	return ""
}

// ParseQuality does a best-effort guess at a release's quality from its
// title or filename, the same kind of source tagging a torrent/NZB release
// name usually carries (e.g. "Movie.Name.2024.2160p.BluRay.x265-GROUP").
// Source and resolution are detected independently, so their order and
// whatever sits between them don't matter. Returns "Unknown" if the two
// don't name a rung of QualityLadder -- this is not a full release-name
// parser, just enough to rank a grabbed release against a Quality Profile's
// cutoff.
func ParseQuality(title string) string {
	source := parseSource(title)
	resolution := parseResolution(title)

	switch source {
	case "":
		return QualityUnknown
	case "DVD", "SDTV":
		return source
	case "Remux":
		// The ladder has no remux below 1080p.
		if resolution == "2160p" {
			return "Remux-2160p"
		}
		return "Remux-1080p"
	case "HDTV":
		if resolution == "" || resolution == "SD" {
			return "SDTV"
		}
	}
	if resolution == "" || resolution == "SD" {
		return QualityUnknown
	}
	return source + "-" + resolution
}

// QualityKnown reports whether quality says what a file is. A file of unknown
// quality is never replaced without the user asking for the release: it may be
// better than anything found (#635).
func QualityKnown(quality string) bool {
	return quality != "" && quality != QualityUnknown
}
