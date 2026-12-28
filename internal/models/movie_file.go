package models

import "time"

// MovieFile is what is recorded about one of a movie's video files, Radarr's
// MovieFile.
type MovieFile struct {
	ID      int `json:"id"`
	MovieID int `json:"movieId"`
	// RelativePath is inside the movie's folder, with forward slashes.
	RelativePath string    `json:"relativePath"`
	Size         int64     `json:"size"`
	DateAdded    time.Time `json:"dateAdded"`
	Quality      string    `json:"quality"`
	Proper       bool      `json:"proper"`
	Real         bool      `json:"real"`
	LanguageIDs  []int     `json:"-"`
	// Languages is LanguageIDs named, for responses.
	Languages    []Language `json:"languages"`
	ReleaseGroup string     `json:"releaseGroup"`
	Edition      string     `json:"edition"`
	IndexerFlags int        `json:"indexerFlags"`
	// MediaInfo is nil when the file has not been, or cannot be, read.
	MediaInfo           *MediaInfo `json:"mediaInfo"`
	QualityCutoffNotMet bool       `json:"qualityCutoffNotMet"`
}

// MediaInfo is what ffprobe says of a file, as Radarr's API gives it.
type MediaInfo struct {
	VideoBitDepth         int              `json:"videoBitDepth"`
	VideoBitrate          int64            `json:"videoBitrate"`
	VideoCodec            string           `json:"videoCodec"`
	VideoFps              float64          `json:"videoFps"`
	VideoDynamicRange     string           `json:"videoDynamicRange"`
	VideoDynamicRangeType string           `json:"videoDynamicRangeType"`
	Resolution            string           `json:"resolution"`
	RunTime               string           `json:"runTime"`
	ScanType              string           `json:"scanType"`
	AudioStreams          []AudioStream    `json:"audioStreams"`
	SubtitleStreams       []SubtitleStream `json:"subtitleStreams"`
}

type AudioStream struct {
	// Language is the container's code, "und" when it names none.
	Language         string  `json:"language"`
	Title            string  `json:"title,omitempty"`
	Codec            string  `json:"codec"`
	Channels         float64 `json:"channels"`
	ChannelPositions string  `json:"channelPositions"`
	Bitrate          int64   `json:"bitrate"`
}

type SubtitleStream struct {
	Language        string `json:"language"`
	Title           string `json:"title,omitempty"`
	Format          string `json:"format"`
	Forced          bool   `json:"forced,omitempty"`
	HearingImpaired bool   `json:"hearingImpaired,omitempty"`
}
