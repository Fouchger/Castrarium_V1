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

// SeriesEpisode is one row of a series' page.
type SeriesEpisode struct {
	ID            int    `json:"id"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Title         string `json:"title"`
	Overview      string `json:"overview"`
	AirDate       string `json:"airDate,omitempty"`
	Monitored     bool   `json:"monitored"`
	HasFile       bool   `json:"hasFile"`
	Quality       string `json:"quality,omitempty"`
	Size          int64  `json:"size"`
	Path          string `json:"path,omitempty"`
	Grabbed       bool   `json:"grabbed"`
}
