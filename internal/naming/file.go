package naming

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/Fouchger/Castrarium/internal/models"
)

// maxNameBytes is the longest name a file may have.
const maxNameBytes = 255

// File is what a name may say about a video file.
type File struct {
	Quality      string
	Proper, Real bool
	ReleaseGroup string
	Edition      string
	// SceneName is the release the file came from, "" if unknown.
	SceneName string
	// Path is the file as it is now.
	Path      string
	MediaInfo *models.MediaInfo
}

func (f File) originalName() string {
	return strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
}

// originalTitle is the release name, else the file's own.
func (f File) originalTitle(c Config) string {
	if f.SceneName != "" {
		return cleanFileName(f.SceneName, c)
	}
	if f.Path == "" {
		return ""
	}
	return cleanFileName(f.originalName(), c)
}

// NeedsMediaInfo reports whether a format names something only the file knows.
func NeedsMediaInfo(format string) bool {
	return strings.Contains(tokenKey(format), "mediainfo")
}

var iso639BT = map[string]string{"ger": "de", "deu": "de", "eng": "en", "fre": "fr", "fra": "fr", "spa": "es",
	"ita": "it", "jpn": "ja", "dut": "nl", "nld": "nl", "chi": "zh", "zho": "zh", "kor": "ko", "rus": "ru",
	"por": "pt", "swe": "sv", "nor": "no", "dan": "da", "fin": "fi", "pol": "pl", "hin": "hi", "ara": "ar",
	"tur": "tr", "cze": "cs", "ces": "cs", "gre": "el", "ell": "el", "hun": "hu", "heb": "he", "tha": "th",
	"afr": "af", "ice": "is", "isl": "is", "rum": "ro", "ron": "ro", "ukr": "uk", "vie": "vi", "ind": "id"}

// languages is the "[EN+DE]" of a media info token. The token's argument keeps
// ("DE+") or drops ("-DE") languages.
func languages(codes []string, filter string, skipEnglishOnly, quoted bool) string {
	var all []string
	for _, code := range codes {
		code = strings.ToLower(strings.TrimSpace(code))
		if code == "" || code == "und" {
			continue
		}
		if short, ok := iso639BT[code]; ok {
			code = short
		}
		if code = strings.ToUpper(code); !slices.Contains(all, code) {
			all = append(all, code)
		}
	}
	kept := all
	switch {
	case strings.HasPrefix(filter, "-"):
		drop := strings.Split(strings.ToUpper(filter), "-")
		kept = slices.DeleteFunc(slices.Clone(all), func(l string) bool { return slices.Contains(drop, l) })
	case filter != "":
		kept = nil
		for _, want := range strings.Split(strings.ToUpper(filter), "+") {
			if slices.Contains(all, want) {
				kept = append(kept, want)
			}
		}
		if strings.HasSuffix(filter, "+") && len(kept) != len(all) {
			kept = append(kept, "--")
		}
	}
	if skipEnglishOnly && len(kept) == 1 && kept[0] == "EN" {
		return ""
	}
	out := strings.Join(kept, "+")
	if quoted && out != "" {
		return "[" + out + "]"
	}
	return out
}

// addFileTokens are the tokens both apps fill from a file.
func addFileTokens(h handlers, c Config, f File, app string, useCurrentName bool) {
	original := f
	if !useCurrentName {
		original.Path = ""
	}
	h.value("{Original Title}", original.originalTitle(c))
	name := ""
	if original.Path != "" {
		name = original.originalName()
	}
	h.value("{Original Filename}", name)
	h.add("{Release Group}", func(t token) string {
		if f.ReleaseGroup == "" {
			return t.orDefault(app)
		}
		return truncate(f.ReleaseGroup, t.arg)
	})
	proper, real := "", ""
	if f.Proper {
		proper = "Proper"
	}
	if f.Real {
		real = "REAL"
	}
	h.value("{Quality Title}", f.Quality)
	h.value("{Quality Proper}", proper)
	h.value("{Quality Real}", real)
	h.value("{Quality Full}", strings.TrimSpace(strings.Join([]string{f.Quality, proper, real}, " ")))
	// Castrarium has no custom formats, so these are always empty.
	h.value("{Custom Formats}", "")
	h.value("{Custom Format}", "")

	info := f.MediaInfo
	if info == nil {
		return
	}
	var audio, channels string
	var audioLanguages, subtitles []string
	for i, s := range info.AudioStreams {
		if i == 0 {
			audio = s.Codec
			if s.Channels > 0 {
				channels = strconvChannels(s.Channels)
			}
		}
		audioLanguages = append(audioLanguages, s.Language)
	}
	for _, s := range info.SubtitleStreams {
		subtitles = append(subtitles, s.Language)
	}
	depth := info.VideoBitDepth
	if depth == 0 {
		depth = 8
	}
	h.value("{MediaInfo Video}", info.VideoCodec)
	h.value("{MediaInfo VideoCodec}", info.VideoCodec)
	h.value("{MediaInfo VideoBitDepth}", itoa(depth))
	h.value("{MediaInfo Audio}", audio)
	h.value("{MediaInfo AudioCodec}", audio)
	h.value("{MediaInfo AudioChannels}", channels)
	h.add("{MediaInfo AudioLanguages}", func(t token) string { return languages(audioLanguages, t.arg, true, true) })
	h.add("{MediaInfo AudioLanguagesAll}", func(t token) string { return languages(audioLanguages, t.arg, false, true) })
	h.add("{MediaInfo SubtitleLanguages}", func(t token) string { return languages(subtitles, t.arg, false, true) })
	h.add("{MediaInfo SubtitleLanguagesAll}", func(t token) string { return languages(subtitles, t.arg, false, true) })
	h.value("{MediaInfo Simple}", info.VideoCodec+" "+audio)
	h.add("{MediaInfo Full}", func(t token) string {
		return info.VideoCodec + " " + audio + languages(audioLanguages, t.arg, true, true) + " " + languages(subtitles, t.arg, false, true)
	})
	h.value("{MediaInfo VideoDynamicRange}", info.VideoDynamicRange)
	h.value("{MediaInfo VideoDynamicRangeType}", info.VideoDynamicRangeType)
}
