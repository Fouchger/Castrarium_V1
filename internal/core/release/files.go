package release

// Ported from Sonarr (f8e9c8e) and Radarr (1652275):
// src/NzbDrone.Core/MediaFiles/{FileExtensions,MediaFileExtensions}.cs

import (
	"strings"
	"unicode"

	"github.com/dlclark/regexp2"
)

var fileExtension = newRx(`\.[a-z0-9]{2,4}$`, regexp2.IgnoreCase)

// sdtvExtensions, with the few that differ between the two sources below, are the video extensions both list.
const sdtvExtensions = ".m4v .3gp .nsv .ty .strm .rm .rmvb .m3u .ifo .mov .qt .divx .xvid .bivx .nrg .pva .wmv " +
	".asf .asx .ogm .ogv .m2v .avi .bin .dat .dvr-ms .mpg .mpeg .mp4 .avc .vp3 .svq3 .nuv .viv .dv .fli .flv .wpl"

var seriesExtensions, movieExtensions = extensionTables()

func extensionTables() (series, movie map[string]string) {
	series, movie = map[string]string{}, map[string]string{}
	both := func(exts, quality string) {
		for _, e := range strings.Fields(exts) {
			series[e], movie[e] = quality, quality
		}
	}
	both(".webm", "Unknown")
	both(sdtvExtensions, "SDTV")
	both(".img .iso .vob", "DVD")
	both(".m2ts", "Bluray720p")
	for _, e := range []string{".mkv", ".ts", ".wtv"} {
		series[e] = "HDTV720p"
	}
	movie[".mkv"], movie[".mk3d"], movie[".ts"], movie[".wtv"] = "WEBDL720p", "WEBDL720p", "SDTV", "SDTV"
	return series, movie
}

func removeFileExtension(title string, known map[string]string) string {
	return fileExtension.replaceFunc(title, func(m string) string {
		ext := strings.ToLower(m)
		if _, ok := known[ext]; ok || ext == ".par2" || ext == ".nzb" {
			return ""
		}
		return m
	})
}

// The paths upstream parses come from either platform, so both separators count.
func baseName(path string) string { return path[strings.LastIndexAny(path, `/\`)+1:] }

func parentName(path string) string {
	i := strings.LastIndexAny(path, `/\`)
	if i < 0 {
		return ""
	}
	return baseName(path[:i])
}

func extension(path string) string {
	name := baseName(path)
	if i := strings.LastIndex(name, "."); i >= 0 && i < len(name)-1 {
		return name[i:]
	}
	return ""
}

func nameWithoutExtension(path string) string {
	name := baseName(path)
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[:i]
	}
	return name
}

func hasInvalidPathChars(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}
