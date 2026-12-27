package autosearch

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	nonAlnum   = regexp.MustCompile(`[^a-z0-9]+`)
	yearInName = regexp.MustCompile(`\b(19|20)\d{2}\b`)
	stopWords  = map[string]bool{"the": true, "a": true, "an": true, "and": true, "of": true}

	// titleBreak marks where a release's name ends and its year/source/
	// resolution/codec/season(-episode) tags begin, e.g. the "2024",
	// "2160p", "S01E02" or bare season-pack "S01" in
	// "Movie.Name.2024.2160p.BluRay.x265-GROUP",
	// "Show.Name.S01E02.1080p.WEB-DL" or "Show.Name.S01.1080p.WEB-DL".
	// Everything before the first match is the part compared against the
	// title (movie or series) itself. The bare-season alternative matters
	// for more than single-episode releases (#289): without it, a
	// season-pack release's own "S01"/"COMPLETE" tags stayed in the name
	// part and titleMatches rejected every season pack outright, so
	// selectBestEpisodeRelease's season-pack handling never ran at all.
	titleBreak = regexp.MustCompile(`(?i)(19|20)\d{2}|2160p|1080p|720p|480p|4k|bluray|blu-ray|remux|web-?dl|webrip|\bweb\b|hdtv|dvdrip|x264|x265|h264|h265|\bs\d{1,2}(?:e\d{1,3})?\b`)

	// romanNumerals lets significantWords keep a short roman-numeral token
	// (e.g. the "II" in "Rocky II") instead of dropping it as noise —
	// without it, "Rocky II" and "Rocky" (or "Rocky IV") would normalize
	// to the same string and could match the wrong entry (#289).
	romanNumerals = map[string]bool{
		"i": true, "ii": true, "iii": true, "iv": true, "v": true, "vi": true,
		"vii": true, "viii": true, "ix": true, "x": true, "xi": true, "xii": true,
	}
)

func normalize(s string) string {
	return strings.TrimSpace(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// significantWords drops words too short or too common to tell one title
// from another (so "The Matrix" and "the", "a" don't trip up a comparison
// on their own), joined back into a single space-separated string. A short
// token is kept anyway when it's purely numeric (the "9" in "District 9")
// or a roman numeral (the "II" in "Rocky II") — dropping those lost the
// very thing that tells one title apart from a sequel or a similarly named
// one (#289).
func significantWords(normalized string) string {
	var kept []string
	for _, w := range strings.Fields(normalized) {
		if stopWords[w] {
			continue
		}
		if len(w) <= 2 && !isNumeric(w) && !romanNumerals[w] {
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, " ")
}

// findTitleBreak returns the index titleBreak would cut at, skipping a
// match at index 0. A release whose name is itself a number, e.g. "1917",
// would otherwise have titleBreak's year alternative consume the title as
// if it were the release's own year tag, leaving nothing before it to
// compare against (#289) — so a match right at the start is never the
// break point; the search resumes just past it instead.
func findTitleBreak(releaseTitle string) int {
	rest, offset := releaseTitle, 0
	for {
		loc := titleBreak.FindStringIndex(rest)
		if loc == nil {
			return -1
		}
		if loc[0] != 0 {
			return offset + loc[0]
		}
		if loc[1] >= len(rest) {
			return -1
		}
		rest, offset = rest[loc[1]:], offset+loc[1]
	}
}

// titleMatches compares the title (movie or series) against the release's
// *name part* — everything before its first year/source/resolution/codec/
// season-episode tag — rather than a plain substring check, so "The
// Matrix" doesn't wrongly match a release of "The Matrix Reloaded" just
// because every word of the shorter title also appears in the longer one.
func titleMatches(title, releaseTitle string) bool {
	namePart := releaseTitle
	if idx := findTitleBreak(releaseTitle); idx >= 0 {
		namePart = releaseTitle[:idx]
	}
	want := significantWords(normalize(title))
	got := significantWords(normalize(namePart))
	if want == "" {
		// A title with nothing but short/stop words (rare) — fall back to
		// a plain equality check on the normalized name part.
		return normalize(namePart) == normalize(title)
	}
	return got == want
}

// yearMatches rejects a *clear* mismatch — a different year explicitly
// present in the release's title — per #246's scope ("reject ... clearly
// wrong (title/year mismatch)"). A release with no year token at all isn't
// rejected on this basis alone: plenty of real releases omit it.
func yearMatches(movieYear int, releaseTitle string) bool {
	if movieYear == 0 {
		return true
	}
	years := yearInName.FindAllString(releaseTitle, -1)
	if len(years) == 0 {
		return true
	}
	want := strconv.Itoa(movieYear)
	for _, y := range years {
		if y == want {
			return true
		}
	}
	return false
}
