// Package release parses release names (docs/design/decision-engine.md, section 3). The parsers, ported from Sonarr
// and Radarr, follow in the next part of issue #733; testdata holds the upstream cases they must pass.
package release

// Quality is what a release name says about the video. Name keeps the values Castrarium already stores.
type Quality struct {
	Name       string // such as "WEBDL-1080p"
	Source     string
	Resolution int // lines, 0 when unknown
	Modifier   string
	Version    int // 2 for a PROPER or REPACK
	Real       int
	IsRepack   bool
	// How the source and resolution were found: "Unknown", "Name", "Extension" or "MediaInfo".
	SourceDetection     string
	ResolutionDetection string
}

// Language is a language named by a release, such as "French". "Original" means the title's original language.
type Language string

// Parsed is what a release name says, before it is matched to anything in the library.
type Parsed struct {
	ReleaseTitle     string   // the whole name, as given
	Title            string   // as written
	Titles           []string // candidate titles, including alternates
	TitleWithoutYear string
	Year             int
	TmdbID           int    // from a {tmdb-123} style tag in the name
	ImdbID           string // "tt…"

	Seasons          []int
	Episodes         []int
	AbsoluteEpisodes []int
	// SpecialAbsoluteEpisodes are anime specials numbered between episodes, such as 5.5.
	SpecialAbsoluteEpisodes []float64
	AirDate                 string // daily shows, as 2006-01-02
	DailyPart               int
	FullSeason              bool
	PartialSeason           bool
	MultiSeason             bool
	SeasonPart              int
	SeasonTitle             bool // only a season title was recognised
	SeasonExtra             bool
	SplitEpisode            bool
	Special                 bool
	ReleaseType             ReleaseType

	Quality       Quality
	Languages     []Language
	ReleaseGroup  string
	Edition       string
	Hash          string
	HardcodedSubs string // the language of burnt in subtitles, or ""
}

// ReleaseType is Sonarr's classification of how many episodes a release holds.
type ReleaseType string

const (
	UnknownRelease  ReleaseType = "Unknown"
	SingleEpisode   ReleaseType = "SingleEpisode"
	MultiEpisode    ReleaseType = "MultiEpisode"
	SeasonPack      ReleaseType = "SeasonPack"
	MultiSeasonPack ReleaseType = "MultiSeasonPack"
)

// Subtitle is what a subtitle file name says.
type Subtitle struct {
	Title    string
	RawTitle string
	Language Language
	Tags     []string
}
