package release

// Ported from Sonarr (f8e9c8e) and Radarr (1652275):
// src/NzbDrone.Core/Parser/QualityParser.cs, Qualities/{Quality,QualityFinder,QualitySource}.cs
//
// The two sources name and rank qualities differently, so each keeps its own table. Name is the display name, which
// is what Castrarium stores.

import (
	"slices"
	"strconv"
	"strings"
)

const (
	detectedUnknown   = "Unknown"
	detectedName      = "Name"
	detectedExtension = "Extension"
)

// definition is one upstream Quality: its member name, what it is stored as and what it is made of.
type definition struct {
	member, name, source string
	resolution           int
	modifier             string
}

var seriesSources = []string{"Unknown", "Television", "TelevisionRaw", "Web", "WebRip", "DVD", "Bluray", "BlurayRaw"}

var movieSources = []string{"UNKNOWN", "CAM", "TELESYNC", "TELECINE", "WORKPRINT", "DVD", "TV", "WEBDL", "WEBRIP", "BLURAY"}

var seriesQualities = []definition{
	{"Unknown", "Unknown", "Unknown", 0, ""},
	{"SDTV", "SDTV", "Television", 480, ""},
	{"DVD", "DVD", "DVD", 480, ""},
	{"WEBDL1080p", "WEBDL-1080p", "Web", 1080, ""},
	{"HDTV720p", "HDTV-720p", "Television", 720, ""},
	{"WEBDL720p", "WEBDL-720p", "Web", 720, ""},
	{"Bluray720p", "Bluray-720p", "Bluray", 720, ""},
	{"Bluray1080p", "Bluray-1080p", "Bluray", 1080, ""},
	{"WEBDL480p", "WEBDL-480p", "Web", 480, ""},
	{"HDTV1080p", "HDTV-1080p", "Television", 1080, ""},
	{"RAWHD", "Raw-HD", "TelevisionRaw", 1080, ""},
	{"WEBRip480p", "WEBRip-480p", "WebRip", 480, ""},
	{"Bluray480p", "Bluray-480p", "Bluray", 480, ""},
	{"Bluray576p", "Bluray-576p", "Bluray", 576, ""},
	{"WEBRip720p", "WEBRip-720p", "WebRip", 720, ""},
	{"WEBRip1080p", "WEBRip-1080p", "WebRip", 1080, ""},
	{"HDTV2160p", "HDTV-2160p", "Television", 2160, ""},
	{"WEBRip2160p", "WEBRip-2160p", "WebRip", 2160, ""},
	{"WEBDL2160p", "WEBDL-2160p", "Web", 2160, ""},
	{"Bluray2160p", "Bluray-2160p", "Bluray", 2160, ""},
	{"Bluray1080pRemux", "Bluray-1080p Remux", "BlurayRaw", 1080, ""},
	{"Bluray2160pRemux", "Bluray-2160p Remux", "BlurayRaw", 2160, ""},
}

var movieQualities = []definition{
	{"Unknown", "Unknown", "UNKNOWN", 0, "NONE"},
	{"WORKPRINT", "WORKPRINT", "WORKPRINT", 0, "NONE"},
	{"CAM", "CAM", "CAM", 0, "NONE"},
	{"TELESYNC", "TELESYNC", "TELESYNC", 0, "NONE"},
	{"TELECINE", "TELECINE", "TELECINE", 0, "NONE"},
	{"DVDSCR", "DVDSCR", "DVD", 480, "SCREENER"},
	{"REGIONAL", "REGIONAL", "DVD", 480, "REGIONAL"},
	{"SDTV", "SDTV", "TV", 480, "NONE"},
	{"DVD", "DVD", "DVD", 0, "NONE"},
	{"DVDR", "DVD-R", "DVD", 480, "REMUX"},
	{"HDTV720p", "HDTV-720p", "TV", 720, "NONE"},
	{"HDTV1080p", "HDTV-1080p", "TV", 1080, "NONE"},
	{"HDTV2160p", "HDTV-2160p", "TV", 2160, "NONE"},
	{"WEBDL480p", "WEBDL-480p", "WEBDL", 480, "NONE"},
	{"WEBDL720p", "WEBDL-720p", "WEBDL", 720, "NONE"},
	{"WEBDL1080p", "WEBDL-1080p", "WEBDL", 1080, "NONE"},
	{"WEBDL2160p", "WEBDL-2160p", "WEBDL", 2160, "NONE"},
	{"Bluray480p", "Bluray-480p", "BLURAY", 480, "NONE"},
	{"Bluray576p", "Bluray-576p", "BLURAY", 576, "NONE"},
	{"Bluray720p", "Bluray-720p", "BLURAY", 720, "NONE"},
	{"Bluray1080p", "Bluray-1080p", "BLURAY", 1080, "NONE"},
	{"Bluray2160p", "Bluray-2160p", "BLURAY", 2160, "NONE"},
	{"Remux1080p", "Remux-1080p", "BLURAY", 1080, "REMUX"},
	{"Remux2160p", "Remux-2160p", "BLURAY", 2160, "REMUX"},
	{"BRDISK", "BR-DISK", "BLURAY", 1080, "BRDISK"},
	{"RAWHD", "Raw-HD", "TV", 1080, "RAWHD"},
	{"WEBRip480p", "WEBRip-480p", "WEBRIP", 480, "NONE"},
	{"WEBRip720p", "WEBRip-720p", "WEBRIP", 720, "NONE"},
	{"WEBRip1080p", "WEBRip-1080p", "WEBRIP", 1080, "NONE"},
	{"WEBRip2160p", "WEBRip-2160p", "WEBRIP", 2160, "NONE"},
}

// qualityResult builds up a Quality as upstream's QualityModel does.
type qualityResult struct {
	q   Quality
	def definition
}

func newQualityResult(table []definition) *qualityResult {
	r := &qualityResult{q: Quality{Version: 1, SourceDetection: detectedUnknown, ResolutionDetection: detectedUnknown}}
	r.def = table[0]
	return r
}

func (r *qualityResult) set(table []definition, member string) {
	i := slices.IndexFunc(table, func(d definition) bool { return d.member == member })
	r.def = table[i]
}

func (r *qualityResult) unknown() bool { return r.def.member == "Unknown" }

func (r qualityResult) quality() Quality {
	q := r.q
	q.Name, q.Source, q.Modifier = r.def.name, r.def.source, r.def.modifier
	if q.Resolution == 0 {
		q.Resolution = r.def.resolution
	}
	return q
}

// modifiers reads REPACK, PROPER, version and REAL, which both sources do the same way.
func (r *qualityResult) modifiers(name, normalized string, version, proper, repack, real *rx) {
	m, versioned := version.find(normalized)
	n := 0
	if versioned {
		n, _ = strconv.Atoi(m.group("version"))
		r.q.Version = n
	}
	next := 2
	if versioned {
		next = n + 1
	}
	if proper.is(normalized) {
		r.q.Version = next
	}
	if repack.is(normalized) {
		r.q.Version = next
		r.q.IsRepack = true
	}
	r.q.Real = len(real.all(name))
}

// resolutionOf reads the resolution in lines, or 0.
func resolutionOf(name string, resolution, alternative *rx) int {
	if m, ok := resolution.find(name); ok {
		for _, r := range []int{360, 480, 540, 576, 720, 1080, 2160} {
			if m.has("R" + strconv.Itoa(r) + "p") {
				return r
			}
		}
	}
	if m, ok := alternative.find(name); ok && m.has("R2160p") {
		return 2160
	}
	return 0
}

func otherSource(name string, re *rx) string {
	m, ok := re.find(name)
	switch {
	case ok && m.has("sdtv"):
		return "SDTV"
	case ok && m.has("hdtv"):
		return "HDTV720p"
	}
	return "Unknown"
}

func sdResolution(r int) bool { return r == 360 || r == 480 || r == 540 || r == 576 }

// byResolution picks prefix2160p, prefix1080p or prefix720p, else other.
func byResolution(prefix string, resolution int, other string) string {
	switch resolution {
	case 2160, 1080, 720:
		return prefix + strconv.Itoa(resolution) + "p"
	}
	return other
}

// SeriesQuality is what Sonarr reads in a release or file name.
func SeriesQuality(name string) Quality {
	return guard(newQualityResult(seriesQualities).quality(), func() Quality { return parseSeriesQuality(cut(name)).quality() })
}

func parseSeriesQuality(name string) *qualityResult {
	if strings.TrimSpace(name) == "" {
		return newQualityResult(seriesQualities)
	}
	name = strings.TrimSpace(name)
	r := parseSeriesQualityName(name)
	if r.unknown() && !hasInvalidPathChars(name) {
		member, ok := seriesExtensions[strings.ToLower(extension(name))]
		if !ok {
			member = "Unknown"
		}
		r.set(seriesQualities, member)
		r.q.SourceDetection, r.q.ResolutionDetection = detectedExtension, detectedExtension
	}
	return r
}

func parseSeriesQualityName(name string) *qualityResult {
	normalized := strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	r := newQualityResult(seriesQualities)
	r.modifiers(name, normalized, sonarrQualityVersionRegex, sonarrQualityProperRegex, sonarrQualityRepackRegex, sonarrQualityRealRegex)
	done := func(member string) *qualityResult {
		r.set(seriesQualities, member)
		return r
	}
	has := func(s string) bool { return containsFold(normalized, s) }

	if sonarrQualityRawHDRegex.is(normalized) {
		r.q.SourceDetection, r.q.ResolutionDetection = detectedName, detectedName
		return done("RAWHD")
	}
	source, sourced := sonarrQualitySourceRegex.last(normalized)
	resolution := resolutionOf(normalized, sonarrQualityResolutionRegex, sonarrQualityAlternativeResolutionRegex)
	codec, coded := sonarrQualityCodecRegex.find(normalized)
	remux := sonarrQualityRemuxRegex.is(normalized)
	if resolution != 0 {
		r.q.ResolutionDetection = detectedName
	}

	if sourced {
		r.q.SourceDetection = detectedName
		switch {
		case source.has("bluray"):
			switch {
			case coded && (codec.has("xvid") || codec.has("divx")):
				return done("Bluray480p")
			case resolution == 2160 && remux:
				return done("Bluray2160pRemux")
			case resolution == 2160:
				return done("Bluray2160p")
			case resolution == 1080 && remux:
				return done("Bluray1080pRemux")
			case resolution == 1080:
				return done("Bluray1080p")
			case resolution == 576:
				return done("Bluray576p")
			case sdResolution(resolution):
				return done("Bluray480p")
			// A remux without a source is 1080p; a 720p remux falls back to 720p BluRay.
			case remux && resolution != 720:
				return done("Bluray1080pRemux")
			}
			return done("Bluray720p")
		case source.has("webdl"):
			if resolution == 0 && strings.Contains(name, "[WEBDL]") {
				return done("WEBDL720p")
			}
			return done(byResolution("WEBDL", resolution, "WEBDL480p"))
		case source.has("webrip"):
			return done(byResolution("WEBRip", resolution, "WEBRip480p"))
		case source.has("hdtv"):
			switch {
			case sonarrQualityMPEG2Regex.is(normalized):
				return done("RAWHD")
			case resolution != 2160 && resolution != 1080 && resolution != 720 && strings.Contains(name, "[HDTV]"):
				return done("HDTV720p")
			}
			return done(byResolution("HDTV", resolution, "SDTV"))
		case source.has("bdrip") || source.has("brrip"):
			return done(byResolution("Bluray", resolution, "Bluray480p"))
		case source.has("dvd"):
			return done("DVD")
		case source.has("pdtv") || source.has("sdtv") || source.has("dsr") || source.has("tvrip"):
			switch {
			case resolution == 1080 || has("1080p"):
				return done("HDTV1080p")
			case resolution == 720 || has("720p"):
				return done("HDTV720p")
			case sonarrQualityHighDefPdtvRegex.is(normalized):
				r.q.ResolutionDetection = detectedName
				return done("HDTV720p")
			}
			return done("SDTV")
		}
	}

	if !sourced && remux && resolution != 0 {
		r.q.SourceDetection = detectedUnknown
		switch resolution {
		case 480:
			return done("Bluray480p")
		case 720:
			return done("Bluray720p")
		case 2160:
			return done("Bluray2160pRemux")
		case 1080:
			return done("Bluray1080pRemux")
		}
	}

	if sonarrQualityAnimeBlurayRegex.is(normalized) {
		r.q.SourceDetection = detectedName
		named := func(member string) *qualityResult {
			r.q.ResolutionDetection = detectedName
			return done(member)
		}
		switch {
		case sdResolution(resolution) || has("480p"):
			return named("DVD")
		case resolution == 1080 || has("1080p"):
			if remux {
				return named("Bluray1080pRemux")
			}
			return named("Bluray1080p")
		case resolution == 2160 || has("2160p"):
			if remux {
				return named("Bluray2160pRemux")
			}
			return named("Bluray2160p")
		case remux && resolution != 720:
			return done("Bluray1080pRemux")
		}
		return done("Bluray720p")
	}

	if sonarrQualityAnimeWebDlRegex.is(normalized) {
		r.q.SourceDetection = detectedName
		named := func(member string) *qualityResult {
			r.q.ResolutionDetection = detectedName
			return done(member)
		}
		switch {
		case sdResolution(resolution) || has("480p"):
			return named("WEBDL480p")
		case resolution == 1080 || has("1080p"):
			return named("WEBDL1080p")
		case resolution == 2160 || has("2160p"):
			return named("WEBDL2160p")
		}
		return done("WEBDL720p")
	}

	if resolution != 0 {
		source := "Unknown"
		if remux {
			r.q.SourceDetection = detectedName
			source = "BlurayRaw"
		} else if member, ok := seriesExtensions[strings.ToLower(extension(name))]; ok && member != "Unknown" {
			r.q.SourceDetection = detectedExtension
			r.set(seriesQualities, member)
			source = r.def.source
		}
		r.q.ResolutionDetection = detectedName
		lines := resolution
		if sdResolution(resolution) {
			lines = 480
		}
		if source == "Unknown" {
			return done(byResolution("HDTV", lines, "SDTV"))
		}
		return done(findSeriesQuality(source, lines))
	}

	switch {
	case coded && codec.has("x264"):
		return done("SDTV")
	case strings.Contains(normalized, "848x480"):
		r.q.ResolutionDetection = detectedName
		switch {
		case strings.Contains(normalized, "dvd"):
			r.q.SourceDetection = detectedName
			return done("DVD")
		case has("bluray"):
			r.q.SourceDetection = detectedName
			return done("Bluray480p")
		}
		return done("SDTV")
	case has("1280x720"), has("1920x1080"):
		r.q.ResolutionDetection = detectedName
		lines := "1080p"
		if has("1280x720") {
			lines = "720p"
		}
		if has("bluray") {
			r.q.SourceDetection = detectedName
			return done("Bluray" + lines)
		}
		return done("HDTV" + lines)
	}
	for _, lines := range []string{"720p", "1080p", "2160p"} {
		if has("bluray" + lines) {
			r.q.SourceDetection, r.q.ResolutionDetection = detectedName, detectedName
			return done("Bluray" + lines)
		}
	}
	if member := otherSource(normalized, sonarrQualityOtherSourceRegex); member != "Unknown" {
		r.q.SourceDetection = detectedName
		return done(member)
	}
	return r
}

func findSeriesQuality(source string, resolution int) string {
	for _, d := range seriesQualities {
		if d.source == source && d.resolution == resolution {
			return d.member
		}
	}
	// 576p from television or the web is not rolled up to Bluray 576p.
	if resolution < 720 {
		switch source {
		case "Television":
			return "SDTV"
		case "Web":
			return "WEBDL480p"
		case "WebRip":
			return "WEBRip480p"
		}
	}
	return nearest(seriesQualities, seriesSources, source, func(d definition) bool { return d.resolution == resolution })
}

// nearest is the quality among those accepted whose source ranks closest at or above the wanted one.
func nearest(table []definition, order []string, source string, accept func(definition) bool) string {
	best, bestRank := "Unknown", len(order)
	for _, d := range table {
		rank := slices.Index(order, d.source)
		if accept(d) && rank >= slices.Index(order, source) && rank < bestRank {
			best, bestRank = d.member, rank
		}
	}
	return best
}

// MovieQuality is what Radarr reads in a release or file name.
func MovieQuality(name string) Quality {
	return guard(newQualityResult(movieQualities).quality(), func() Quality { return parseMovieQuality(cut(name)).quality() })
}

func parseMovieQuality(name string) *qualityResult {
	if strings.TrimSpace(name) == "" {
		return newQualityResult(movieQualities)
	}
	name = strings.TrimSpace(name)
	r := parseMovieQualityName(name)
	if r.unknown() && !hasInvalidPathChars(name) {
		member, ok := movieExtensions[strings.ToLower(extension(name))]
		if !ok {
			member = "Unknown"
		}
		r.set(movieQualities, member)
		r.q.SourceDetection, r.q.ResolutionDetection = detectedExtension, detectedExtension
	}
	return r
}

func parseMovieQualityName(name string) *qualityResult {
	normalized := strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	r := newQualityResult(movieQualities)
	r.modifiers(name, normalized, radarrQualityVersionRegex, radarrQualityProperRegex, radarrQualityRepackRegex, radarrQualityRealRegex)
	done := func(member string) *qualityResult {
		r.set(movieQualities, member)
		return r
	}
	has := func(s string) bool { return containsFold(normalized, s) }

	source, sourced := radarrQualitySourceRegex.last(normalized)
	resolution := resolutionOf(normalized, radarrQualityResolutionRegex, radarrQualityAlternativeResolutionRegex)
	codec, coded := radarrQualityCodecRegex.find(normalized)
	remux := radarrQualityRemuxRegex.is(normalized) || radarrQualityGermanRemuxRegex.is(normalized)
	brdisk := radarrQualityBRDISKRegex.is(normalized)

	if radarrQualityRawHDRegex.is(normalized) && !brdisk {
		r.q.SourceDetection, r.q.ResolutionDetection = detectedName, detectedName
		return done("RAWHD")
	}
	if resolution != 0 {
		r.q.ResolutionDetection = detectedName
	}

	if sourced {
		r.q.SourceDetection = detectedName
		switch {
		case source.has("bluray"):
			switch {
			case brdisk:
				return done("BRDISK")
			case coded && (codec.has("xvid") || codec.has("divx")):
				return done("Bluray480p")
			case resolution == 2160 && remux:
				return done("Remux2160p")
			case resolution == 2160:
				return done("Bluray2160p")
			case resolution == 1080 && remux:
				return done("Remux1080p")
			case resolution == 1080:
				return done("Bluray1080p")
			case resolution == 720:
				return done("Bluray720p")
			case resolution == 576:
				return done("Bluray576p")
			case sdResolution(resolution):
				return done("Bluray480p")
			case remux:
				return done("Remux1080p")
			}
			return done("Bluray720p")
		case source.has("webdl"):
			if resolution == 0 && strings.Contains(name, "[WEBDL]") {
				return done("WEBDL720p")
			}
			return done(byResolution("WEBDL", resolution, "WEBDL480p"))
		case source.has("webrip"):
			return done(byResolution("WEBRip", resolution, "WEBRip480p"))
		case source.has("scr"):
			return done("DVDSCR")
		case source.has("cam"):
			return done("CAM")
		case source.has("ts"):
			r.q.Resolution = resolution
			return done("TELESYNC")
		case source.has("tc"):
			return done("TELECINE")
		case source.has("wp"):
			return done("WORKPRINT")
		case source.has("regional"):
			return done("REGIONAL")
		case source.has("hdtv"):
			switch {
			case radarrQualityMPEG2Regex.is(normalized):
				return done("RAWHD")
			case resolution != 2160 && resolution != 1080 && resolution != 720 && strings.Contains(name, "[HDTV]"):
				return done("HDTV720p")
			}
			return done(byResolution("HDTV", resolution, "SDTV"))
		case source.has("bdrip") || source.has("brrip"):
			if resolution == 576 {
				return done("Bluray576p")
			}
			return done(byResolution("Bluray", resolution, "Bluray480p"))
		case source.has("dvdr"):
			return done("DVDR")
		case source.has("dvd"):
			return done("DVD")
		case source.has("pdtv") || source.has("sdtv") || source.has("dsr") || source.has("tvrip"):
			switch {
			case resolution == 1080 || has("1080p"):
				return done("HDTV1080p")
			case resolution == 720 || has("720p"):
				return done("HDTV720p")
			case radarrQualityHighDefPdtvRegex.is(normalized):
				r.q.ResolutionDetection = detectedName
				return done("HDTV720p")
			}
			return done("SDTV")
		}
	}

	if !sourced && remux && resolution != 0 {
		r.q.SourceDetection = detectedUnknown
		switch resolution {
		case 480:
			return done("Bluray480p")
		case 720:
			return done("Bluray720p")
		case 2160:
			return done("Remux2160p")
		case 1080:
			return done("Remux1080p")
		}
	}

	if radarrQualityAnimeBlurayRegex.is(normalized) {
		r.q.SourceDetection = detectedName
		named := func(member string) *qualityResult {
			r.q.ResolutionDetection = detectedName
			return done(member)
		}
		switch {
		case sdResolution(resolution) || has("480p"):
			return named("DVD")
		case resolution == 1080 || has("1080p"):
			if remux {
				return named("Remux1080p")
			}
			return named("Bluray1080p")
		case resolution == 2160 || has("2160p"):
			if remux {
				return named("Remux2160p")
			}
			return named("Bluray2160p")
		case remux && resolution != 720:
			return done("Remux1080p")
		}
		return done("Bluray720p")
	}

	if radarrQualityAnimeWebDlRegex.is(normalized) {
		r.q.SourceDetection = detectedName
		named := func(member string) *qualityResult {
			r.q.ResolutionDetection = detectedName
			return done(member)
		}
		switch {
		case sdResolution(resolution) || has("480p"):
			return named("WEBDL480p")
		case resolution == 1080 || has("1080p"):
			return named("WEBDL1080p")
		case resolution == 2160 || has("2160p"):
			return named("WEBDL2160p")
		}
		return done("WEBDL720p")
	}

	if resolution != 0 {
		source, modifier := "UNKNOWN", "NONE"
		if remux {
			r.q.SourceDetection = detectedName
			source, modifier = "BLURAY", "REMUX"
		} else if member, ok := movieExtensions[strings.ToLower(extension(name))]; ok && member != "Unknown" {
			r.q.SourceDetection = detectedExtension
			r.set(movieQualities, member)
			source = r.def.source
		}
		r.q.ResolutionDetection = detectedName
		lines := resolution
		if sdResolution(resolution) {
			lines = 480
		}
		if source == "UNKNOWN" {
			return done(byResolution("HDTV", lines, "SDTV"))
		}
		return done(findMovieQuality(source, lines, modifier))
	}

	switch {
	case coded && codec.has("x264"):
		return done("SDTV")
	case has("848x480"):
		r.q.ResolutionDetection = detectedName
		switch {
		case strings.Contains(normalized, "dvd"):
			r.q.SourceDetection = detectedName
			return done("DVD")
		case has("bluray"):
			r.q.SourceDetection = detectedName
			return done("Bluray480p")
		}
		return done("SDTV")
	case has("1280x720"), has("1920x1080"):
		r.q.ResolutionDetection = detectedName
		lines := "1080p"
		if has("1280x720") {
			lines = "720p"
		}
		if has("bluray") {
			r.q.SourceDetection = detectedName
			return done("Bluray" + lines)
		}
		return done("HDTV" + lines)
	}
	for _, lines := range []string{"720p", "1080p", "2160p"} {
		if has("bluray" + lines) {
			r.q.SourceDetection, r.q.ResolutionDetection = detectedName, detectedName
			return done("Bluray" + lines)
		}
	}
	if member := otherSource(normalized, radarrQualityOtherSourceRegex); member != "Unknown" {
		r.q.SourceDetection = detectedName
		return done(member)
	}
	return r
}

func findMovieQuality(source string, resolution int, modifier string) string {
	for _, d := range movieQualities {
		if d.source == source && d.resolution == resolution && d.modifier == modifier {
			return d.member
		}
	}
	var anyResolution []definition
	for _, d := range movieQualities {
		if d.source == source && d.resolution == 0 && d.modifier == modifier && d.member != "Unknown" {
			anyResolution = append(anyResolution, d)
		}
	}
	if len(anyResolution) == 1 {
		return anyResolution[0].member
	}
	for _, d := range anyResolution {
		if slices.Index(movieSources, d.source) >= slices.Index(movieSources, source) {
			return d.member
		}
	}
	return nearest(movieQualities, movieSources, source, func(d definition) bool {
		return d.modifier == modifier && d.resolution == resolution
	})
}
