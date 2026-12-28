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
}

// Language is a language named by a release, such as "French". "Original" means the title's original language.
type Language string

// Parsed is what a release name says, before it is matched to anything in the library.
type Parsed struct {
	Title            string   // as written
	Titles           []string // candidate titles, including alternates
	Year             int
	Seasons          []int
	Episodes         []int
	AbsoluteEpisodes []int
	AirDate          string // daily shows, as 2006-01-02
	FullSeason       bool
	PartialSeason    bool
	MultiSeason      bool
	Special          bool
	SeasonExtra      bool
	Quality          Quality
	Languages        []Language
	ReleaseGroup     string
	Edition          string
	Hash             string
}
