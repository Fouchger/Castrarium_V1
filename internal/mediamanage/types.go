// What an import may bring into the library (design/download-pipeline.md,
// section 7, invariant 5). A release can be anything its uploader likes, so
// the types are listed rather than the dangerous ones refused.
//
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr, commit
// f8e9c8e: src/NzbDrone.Core/MediaFiles/MediaFileExtensions.cs and
// Extras/Subtitles/SubtitleFileExtensions.cs. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package mediamanage

import (
	"path/filepath"
	"strings"
)

// Sonarr's list without what is not one playable file: disk images (.img,
// .iso, .vob, .ifo, .nrg), which need the raw disk release rule first;
// playlists (.m3u, .strm, .wpl, .asx); and .bin and .dat, which can be
// anything. .mk3d is added, from Radarr (commit 1652275),
// src/NzbDrone.Core/MediaFiles/MediaFileExtensions.cs.
var videoExtensions = map[string]bool{
	".3gp": true, ".asf": true, ".avc": true, ".avi": true, ".bivx": true,
	".divx": true, ".dv": true, ".dvr-ms": true, ".fli": true, ".flv": true,
	".m2ts": true, ".m2v": true, ".m4v": true, ".mk3d": true, ".mkv": true,
	".mov": true, ".mp4": true, ".mpeg": true, ".mpg": true, ".nsv": true,
	".nuv": true, ".ogm": true, ".ogv": true, ".pva": true, ".qt": true,
	".rm": true, ".rmvb": true, ".svq3": true, ".ts": true, ".ty": true,
	".viv": true, ".vp3": true, ".webm": true, ".wmv": true, ".wtv": true,
	".xvid": true,
}

// Sonarr's SubtitleFileExtensions.
var subtitleExtensions = map[string]bool{
	".aqt": true, ".ass": true, ".idx": true, ".jss": true, ".psb": true,
	".rt": true, ".smi": true, ".srt": true, ".ssa": true, ".sub": true,
	".txt": true, ".utf": true, ".utf-8": true, ".utf8": true, ".vtt": true,
}

// IsVideo reports whether path names a video file.
func IsVideo(path string) bool {
	return videoExtensions[strings.ToLower(filepath.Ext(path))]
}

// IsSubtitle reports whether path names a subtitle file.
func IsSubtitle(path string) bool {
	return subtitleExtensions[strings.ToLower(filepath.Ext(path))]
}
