package models

// SeriesStatistics counts a series' or season's episodes the way Sonarr does.
type SeriesStatistics struct {
	SeasonCount           int      `json:"seasonCount"`
	EpisodeCount          int      `json:"episodeCount"`
	EpisodeFileCount      int      `json:"episodeFileCount"`
	TotalEpisodeCount     int      `json:"totalEpisodeCount"`
	MonitoredEpisodeCount int      `json:"monitoredEpisodeCount"`
	SizeOnDisk            int64    `json:"sizeOnDisk"`
	Qualities             []string `json:"episodeFileQualities,omitempty"`
}

// SeriesIndexSeason is one season in the Series index.
type SeriesIndexSeason struct {
	SeasonNumber int              `json:"seasonNumber"`
	Monitored    bool             `json:"monitored"`
	Statistics   SeriesStatistics `json:"statistics"`
}

// SeriesIndexItem is one series in the Series index.
type SeriesIndexItem struct {
	SeriesLibraryEntry
	Path           string              `json:"path"`
	NextAiring     string              `json:"nextAiring,omitempty"`
	PreviousAiring string              `json:"previousAiring,omitempty"`
	Statistics     SeriesStatistics    `json:"statistics"`
	Seasons        []SeriesIndexSeason `json:"seasons"`
	Tags           []int               `json:"tags"`
}

// Tag labels series.
type Tag struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}
