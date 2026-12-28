// What an import may bring into the library (design/download-pipeline.md,
// section 7, invariant 5). A release can be anything its uploader likes, so
// the types are listed rather than the dangerous ones refused.

package mediamanage

import (
	"path/filepath"
	"strings"
)

var videoExtensions = map[string]bool{
	".avi": true, ".flv": true, ".iso": true, ".m2ts": true, ".m4v": true,
	".mkv": true, ".mov": true, ".mp4": true, ".mpeg": true, ".mpg": true,
	".ts": true, ".webm": true, ".wmv": true,
}

// Sonarr's SubtitleFileExtensions.
var subtitleExtensions = map[string]bool{
	".aqt": true, ".ass": true, ".idx": true, ".jss": true, ".pjs": true,
	".psb": true, ".rt": true, ".smi": true, ".srt": true, ".ssa": true,
	".sub": true, ".sup": true, ".utf": true, ".utf-8": true, ".utf8": true,
	".vtt": true,
}

// IsVideo reports whether path names a video file.
func IsVideo(path string) bool {
	return videoExtensions[strings.ToLower(filepath.Ext(path))]
}

// IsSubtitle reports whether path names a subtitle file.
func IsSubtitle(path string) bool {
	return subtitleExtensions[strings.ToLower(filepath.Ext(path))]
}
