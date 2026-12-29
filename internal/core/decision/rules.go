// The grab rules (docs/design/decision-engine.md, section 6). One rule to a file, each naming its upstream file. They
// read only what is passed to them, so that any decision can be repeated in a test.

package decision

import (
	"cmp"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
)

// Rule objects to a candidate, or passes it with nil.
type Rule interface {
	Check(Snapshot, Candidate) *Rejection
}

// File is the quality of a file, or of a download on its way.
type File struct {
	Quality      string
	Proper, Real bool
	Added        time.Time // when a file was added, zero when unknown
}

// Item is the movie, or one episode, as the library has it.
type Item struct {
	ID        int // the episode's, or the movie's
	AirDate   string
	Runtime   int // minutes, 0 when unknown
	Monitored bool
	File      *File // nil when it has none
	Queued    *File // nil when nothing is downloading
}

// IndexerSettings is what is configured for one indexer.
type IndexerSettings struct {
	Name, Protocol           string
	Priority, MinimumSeeders int
}

// Settings are the media management settings the rules read.
type Settings struct {
	PropersAndRepacks          string // "preferAndUpgrade", "doNotUpgrade" or "doNotPrefer"
	SeasonPackUpgrade          string // "all", "threshold" or "any"
	SeasonPackUpgradeThreshold float64
	SkipFreeSpaceCheck         bool
	MinimumFreeSpaceMB         int
	AllowHardcodedSubs         bool
}

// Snapshot is everything about one title which its releases are judged against, loaded once.
type Snapshot struct {
	Items    []Item // the movie, or every episode of the series
	Profile  models.QualityProfile
	Delay    models.DelayProfile
	Release  []models.ReleaseProfile
	Tags     []int
	Indexers map[int]IndexerSettings
	Settings Settings

	Blocklist []models.BlocklistedRelease
	History   []models.DownloadHistoryEntry // newest first
	FreeSpace int64                         // of the root folder in bytes, 0 when unknown
	Now       time.Time

	UserInvoked bool // a search the user asked for: no delay, monitoring or proper rules
}

// covered are the library items a candidate delivers.
func (s Snapshot) covered(c Candidate) []Item {
	ids := c.Target.EpisodeIDs
	if c.Target.MovieID > 0 {
		ids = []int{c.Target.MovieID}
	}
	want := map[int]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []Item
	for _, item := range s.Items {
		if want[item.ID] {
			out = append(out, item)
		}
	}
	return out
}

func (s Snapshot) protocol(c Candidate) string {
	if p := s.Indexers[c.Indexer.ID].Protocol; p != "" {
		return p
	}
	return models.IndexerProtocolTorrent
}

func (s Snapshot) releaseProfiles(c Candidate) []models.ReleaseProfile {
	return models.EnabledReleaseProfiles(s.Release, s.Tags, c.Indexer.ID)
}

// offered is the candidate's quality, as a file is compared with it.
func offered(c Candidate) File {
	q := c.Parsed.Quality
	return File{Quality: q.Name, Proper: q.Version > 1, Real: q.Real > 0}
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// revision is Sonarr's Revision.CompareTo: REAL, then PROPER.
func (s Snapshot) revision(a, b File) int {
	if s.Settings.PropersAndRepacks == "doNotPrefer" {
		return 0
	}
	return cmp.Or(cmp.Compare(flag(a.Real), flag(b.Real)), cmp.Compare(flag(a.Proper), flag(b.Proper)))
}

func (s Snapshot) revisionUpgrade(current, next File) bool {
	return s.Settings.PropersAndRepacks != "doNotPrefer" &&
		s.Profile.Rank(current.Quality) == s.Profile.Rank(next.Quality) && s.revision(next, current) > 0
}

// cutoffNotMet is Sonarr's CutoffNotMet: current is below the cutoff, or next is a revision of the same quality.
func (s Snapshot) cutoffNotMet(current, next File) bool {
	return s.Profile.CutoffUnmet(current.Quality) ||
		s.Settings.PropersAndRepacks == "preferAndUpgrade" && s.revisionUpgrade(current, next)
}

// upgrade is Sonarr's IsUpgradable: "" when next is better than current, else why current is held on to.
func (s Snapshot) upgrade(current, next File) string {
	quality := cmp.Compare(s.Profile.Rank(next.Quality), s.Profile.Rank(current.Quality))
	switch {
	case quality > 0 && !s.Profile.UpgradeAllowed:
		return "upgrades are not allowed"
	case quality > 0:
		return ""
	case quality < 0:
		return "preference"
	case s.revision(next, current) > 0 && s.Settings.PropersAndRepacks == "preferAndUpgrade":
		return ""
	case s.revision(next, current) != 0:
		return "revision"
	}
	return "preference"
}

// held is why a current file or download is not to be replaced by next, or "". what names it.
func (s Snapshot) held(what string, current, next File) string {
	if !s.cutoffNotMet(current, next) {
		return what + " meets the cutoff: " + current.Quality
	}
	switch s.upgrade(current, next) {
	case "":
		return ""
	case "revision":
		return what + " is of equal or higher revision: " + current.Quality
	case "preference":
		return what + " is of equal or higher preference: " + current.Quality
	}
	return what + " exists and the quality profile does not allow upgrades"
}
