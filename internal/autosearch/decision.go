// Which releases of a movie may be grabbed, why the others may not, and in
// what order.
// Ported from Radarr (GPL-3.0), https://github.com/Radarr/Radarr:
// src/NzbDrone.Core/DecisionEngine (DownloadDecisionMaker.cs,
// DownloadDecisionComparer.cs and Specifications) and
// Parser/ReleaseComparer.cs. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
//
// The quality profile orders the qualities and limits their size; release and
// delay profiles are Sonarr's (rules.go). Radarr's custom format and language
// rules have no settings here.

package autosearch

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
)

// Candidate is a release and the indexer it came from.
type Candidate struct {
	Release         indexers.Release
	IndexerID       int
	IndexerName     string
	Protocol        string
	IndexerPriority int
	// MinimumSeeders is this candidate's own indexer's effective minimum
	// (#528): its own db.Indexer.MinimumSeeders when set, else
	// db.DefaultMinimumSeeders -- resolved once when candidates are built
	// (movie.go/episode.go), since different indexers in the same search
	// can each have their own override.
	MinimumSeeders int
}

// Decision is Radarr's DownloadDecision.
type Decision struct {
	Candidate
	Quality      string
	Proper, Real bool
	LanguageIDs  []int
	ReleaseGroup string
	// MovieMatched is false when the release cannot be told to be the movie
	// searched for; grabbing it needs confirming.
	MovieMatched bool
	Rejections   []string
	// Runtime is the minutes of what the release holds, 0 when unknown.
	Runtime int
	// Pack is a release of a whole season.
	Pack bool
}

// Approved reports whether the release may be grabbed unasked.
func (d Decision) Approved() bool { return len(d.Rejections) == 0 }

// FileState is the quality of a movie's file, or of a release downloading.
type FileState struct {
	Quality      string
	Proper, Real bool
}

// MovieContext is what releases are judged against.
type MovieContext struct {
	// Rules are the delay and release profiles; the quality profile is the
	// movie's own.
	Rules Rules
	Movie models.MovieLibraryEntry
	// Runtime in minutes.
	Runtime int
	// UserInvoked skips delay profiles, as a search the user asked for does.
	UserInvoked bool
	// Titles are the movie's names: its title, original and alternative ones.
	Titles           []string
	ImdbID           string
	OriginalLanguage string
	// Library is the other movies, to tell a release of one of them.
	Library []models.MovieLibraryEntry
	// File is nil when the movie has none, Queued when nothing is downloading.
	File, Queued *FileState
	Blocklist    []models.BlocklistedRelease
	History      []models.DownloadHistoryEntry
	// FreeSpace of the movie's root folder in bytes, or 0 when unknown.
	FreeSpace int64
}

var rawDiscPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:dis[ck])(?:[-_. ]\d+[-_. ])(?:(?:(?:480|720|1080|2160)[ip]|)[-_. ])?(?:Blu\-?ray)`),
	regexp.MustCompile(`(?i)(?:(?:480|720|1080|2160)[ip]|)[-_. ](?:full)[-_. ](?:Blu\-?ray)`),
	regexp.MustCompile(`(?i)(?:\d?x?M?DVD-?[R59])(?:[ ._]|$)`),
}

// seedersProblem is Radarr/Sonarr's torrent seeders check, widened by #528:
// a release with no seeder count at all -- not just a count below the
// minimum -- is rejected too, since a stale search result or a catalog
// definition without a real seeders selector (some always report a fixed
// placeholder, see catalog/acgrip.yml and its siblings) can't be told apart
// from a torrent nobody is seeding. Usenet has no concept of seeders, so
// only a torrent release is judged by this at all.
func seedersProblem(protocol string, seeders *int, minimum int) string {
	if protocol != models.IndexerProtocolTorrent {
		return ""
	}
	if seeders == nil {
		return fmt.Sprintf("Unknown seeders. Minimum seeders: %d", minimum)
	}
	if *seeders < minimum {
		return fmt.Sprintf("Not enough seeders: %d. Minimum seeders: %d", *seeders, minimum)
	}
	return ""
}

// matchMovie reports whether the release is of the movie, else why not.
func matchMovie(m MovieContext, r indexers.Release) (bool, string) {
	if r.TmdbID != 0 && r.TmdbID == m.Movie.TmdbID || r.ImdbID != "" && r.ImdbID == m.ImdbID {
		return true, ""
	}
	name := r.Title
	if i := findTitleBreak(name); i >= 0 {
		name = name[:i]
	}
	if normalize(name) == "" {
		return false, "Unable to parse release"
	}
	for _, title := range m.Titles {
		if normalize(title) != "" && titleMatches(title, r.Title) && yearMatches(m.Movie.Year, r.Title) {
			return true, ""
		}
	}
	for _, other := range m.Library {
		if other.TmdbID != m.Movie.TmdbID && titleMatches(other.Title, r.Title) && yearMatches(other.Year, r.Title) {
			return false, "Wrong movie"
		}
	}
	return false, "Unknown Movie. Unable to match to correct movie using release title."
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// compareRevision is Radarr's Revision.CompareTo: REAL, then PROPER.
func compareRevision(a, b FileState) int {
	// "Do not Prefer" leaves propers and repacks out of it altogether.
	if mediamanage.Current().DownloadPropersAndRepacks == "doNotPrefer" {
		return 0
	}
	return cmp.Or(cmp.Compare(boolInt(a.Real), boolInt(b.Real)), cmp.Compare(boolInt(a.Proper), boolInt(b.Proper)))
}

// cutoffNotMet reports whether current may still be replaced by next: it is
// below the cutoff, or next is a revision of the same quality.
func cutoffNotMet(p models.QualityProfile, current, next FileState) bool {
	return p.CutoffUnmet(current.Quality) || revisionUpgrade(p, current, next)
}

func revisionUpgrade(p models.QualityProfile, current, next FileState) bool {
	return mediamanage.Current().DownloadPropersAndRepacks == "preferAndUpgrade" &&
		p.Rank(current.Quality) == p.Rank(next.Quality) && compareRevision(next, current) > 0
}

// upgradeProblem is Radarr's IsUpgradable: "" if next is better than current,
// else what current is compared with it.
func upgradeProblem(p models.QualityProfile, current, next FileState) string {
	quality := cmp.Compare(p.Rank(next.Quality), p.Rank(current.Quality))
	switch {
	case quality > 0:
		return ""
	case quality < 0:
		return "preference"
	}
	switch revision := compareRevision(next, current); {
	case revision > 0 && mediamanage.Current().DownloadPropersAndRepacks == "preferAndUpgrade":
		return ""
	case revision > 0:
		return "revision"
	case revision < 0:
		return "revision"
	}
	return "preference"
}

func blocklisted(list []models.BlocklistedRelease, c Candidate) bool {
	hash := releaseHash(c.Release)
	return slices.ContainsFunc(list, func(b models.BlocklistedRelease) bool {
		if hash != "" && b.TorrentHash != "" {
			return strings.EqualFold(hash, b.TorrentHash)
		}
		return strings.EqualFold(b.SourceTitle, c.Release.Title) &&
			(b.IndexerName == "" || strings.EqualFold(b.IndexerName, c.IndexerName))
	})
}

var btihPattern = regexp.MustCompile(`(?i)xt=urn:btih:([0-9a-f]{40})(?:&|$)`)

// releaseHash is the release's torrent hash in lower case, or "".
func releaseHash(r indexers.Release) string {
	if r.InfoHash != "" {
		return strings.ToLower(r.InfoHash)
	}
	if m := btihPattern.FindStringSubmatch(r.MagnetURL); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// alreadyImported guards against grabbing again a release that was imported
// at another quality than it was grabbed as.
func alreadyImported(history []models.DownloadHistoryEntry, c Candidate) string {
	// history is newest first.
	i := slices.IndexFunc(history, func(h models.DownloadHistoryEntry) bool { return h.EventType == models.DownloadEventGrabbed })
	if i < 0 {
		return ""
	}
	grabbed := history[i]
	j := slices.IndexFunc(history, func(h models.DownloadHistoryEntry) bool {
		return h.EventType == models.DownloadEventImported && h.TorrentHash == grabbed.TorrentHash
	})
	if j < 0 || history[j].Quality == grabbed.Quality {
		return ""
	}
	if hash := releaseHash(c.Release); hash != "" && strings.EqualFold(hash, grabbed.TorrentHash) {
		return "Has same torrent hash as a grabbed and imported release"
	}
	if strings.EqualFold(c.Release.Title, grabbed.SourceTitle) {
		return "Has same release name as a grabbed and imported release"
	}
	return ""
}

// rejections runs Radarr's specifications. As there, a later group is only
// checked when the earlier one passes.
func rejections(m MovieContext, d Decision) []string {
	var out []string
	reject := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	profile := m.Movie.Profile
	cutoff := profile.Cutoff
	next := FileState{d.Quality, d.Proper, d.Real}

	// There is no Usenet download client.
	if d.Protocol == models.IndexerProtocolUsenet {
		reject("Usenet is not enabled for this movie")
	} else if !m.Rules.Delay.Enabled(d.Protocol) {
		reject("Torrent is not enabled for this movie")
	}
	out = append(out, m.Rules.releaseProblems(profile, d)...)
	if f := m.File; f != nil {
		if !profile.UpgradeAllowed && profile.Rank(next.Quality) > profile.Rank(f.Quality) {
			reject("Existing file and the Quality profile does not allow upgrades")
		}
		if !cutoffNotMet(profile, *f, next) {
			reject("Existing file meets cutoff: %s", cutoff)
		} else {
			switch upgradeProblem(profile, *f, next) {
			case "preference":
				reject("Existing file on disk is of equal or higher preference: %s", f.Quality)
			case "revision":
				reject("Existing file on disk is of equal or higher revision: %s", f.Quality)
			}
		}
	}
	if q := m.Queued; q != nil {
		if !cutoffNotMet(profile, *q, next) {
			reject("Quality for release in queue already meets cutoff: %s", q.Quality)
		} else {
			switch upgradeProblem(profile, *q, next) {
			case "preference":
				reject("Release in queue is of equal or higher preference: %s", q.Quality)
			case "revision":
				reject("Release in queue is of equal or higher revision: %s", q.Quality)
			}
		}
	}
	if slices.ContainsFunc(rawDiscPatterns, func(p *regexp.Regexp) bool { return p.MatchString(d.Release.Title) }) {
		reject("Raw Bluray/DVD release")
	}
	if strings.Contains(strings.ToLower(d.Release.Title), "sample") && d.Release.Size < 70<<20 {
		reject("Sample")
	}
	if reason := seedersProblem(d.Protocol, d.Release.Seeders, d.MinimumSeeders); reason != "" {
		reject("%s", reason)
	}
	if len(out) > 0 {
		return out
	}

	if blocklisted(m.Blocklist, d.Candidate) {
		reject("Release is blocklisted")
	}
	if m.File != nil {
		if reason := alreadyImported(m.History, d.Candidate); reason != "" {
			reject("%s", reason)
		}
	}
	if len(out) > 0 {
		return out
	}

	if !m.UserInvoked {
		revision := m.File != nil && revisionUpgrade(profile, *m.File, next)
		if reason := m.Rules.delayProblem(profile, d, revision, time.Now()); reason != "" {
			reject("%s", reason)
		}
	}
	if reason := freeSpaceProblem(m.FreeSpace, d.Release.Size); reason != "" {
		reject("%s", reason)
	}
	return out
}

func ageRank(published time.Time, now time.Time) float64 {
	hours := now.Sub(published).Hours()
	switch {
	case hours < 1:
		return 1000
	case hours <= 24:
		return 100
	case hours <= 7*24:
		return 10
	}
	return -math.Round(math.Log10(hours / 24))
}

func deref(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// compareDecisions orders two matched decisions across every enabled
// indexer (#529), positive meaning a is preferred: quality first (profile
// rank, then REAL/PROPER), then -- within releases of the same protocol and
// quality -- the exact seeder count, then leechers, then indexer priority,
// then size. Seeders and leechers compare as the real numbers, not Radarr's
// own round(log10(n)) bucketing, which the issue explicitly rejects since it
// ties any two counts that merely share an order of magnitude. A dead
// torrent never reaches this comparison at all: rejections (seedersProblem)
// drops it first, whatever its quality.
//
// #532 may later add a preferred-size tiebreak between the seeder/leecher/
// priority comparison and the final size one; none exists here, on purpose
// -- that issue's own scope, not this one's.
func compareDecisions(p models.QualityProfile, delay models.DelayProfile, a, b Decision, now time.Time) int {
	c := cmp.Or(
		cmp.Compare(p.Rank(a.Quality), p.Rank(b.Quality)),
		compareRevision(FileState{Proper: a.Proper, Real: a.Real}, FileState{Proper: b.Proper, Real: b.Real}),
		cmp.Compare(boolInt(a.Protocol == delay.PreferredProtocol), boolInt(b.Protocol == delay.PreferredProtocol)),
	)
	if a.Protocol == models.IndexerProtocolTorrent && b.Protocol == models.IndexerProtocolTorrent {
		c = cmp.Or(
			c,
			cmp.Compare(deref(a.Release.Seeders), deref(b.Release.Seeders)),
			cmp.Compare(deref(a.Release.Leechers), deref(b.Release.Leechers)),
		)
	} else if a.Protocol == models.IndexerProtocolUsenet && b.Protocol == models.IndexerProtocolUsenet {
		c = cmp.Or(c, cmp.Compare(ageRank(a.Release.PublishDate, now), ageRank(b.Release.PublishDate, now)))
	}
	return cmp.Or(
		c,
		// A lower number is a higher priority.
		cmp.Compare(b.IndexerPriority, a.IndexerPriority),
		cmp.Compare(p.PreferredSizeScore(a.Quality, a.Release.Size, a.Runtime), p.PreferredSizeScore(b.Quality, b.Release.Size, b.Runtime)),
	)
}

// Decide judges the releases found for a movie, the preferred first and
// those not told to be the movie last.
func Decide(m MovieContext, candidates []Candidate) []Decision {
	out := make([]Decision, 0, len(candidates))
	for _, c := range candidates {
		tags := models.ReleaseTags(c.Release.Title, m.Movie.Title)
		d := Decision{
			Candidate:    c,
			Quality:      models.ParseQuality(c.Release.Title),
			LanguageIDs:  models.FileLanguages(tags, m.OriginalLanguage),
			ReleaseGroup: models.ParseReleaseGroup(tags),
			Runtime:      m.Runtime,
		}
		d.Proper, d.Real = models.ParseRevision(tags)
		matched, reason := matchMovie(m, c.Release)
		if matched {
			d.MovieMatched, d.Rejections = true, rejections(m, d)
		} else {
			d.Rejections = []string{reason}
		}
		out = append(out, d)
	}
	now := time.Now()
	slices.SortStableFunc(out, func(a, b Decision) int {
		return cmp.Or(cmp.Compare(boolInt(b.MovieMatched), boolInt(a.MovieMatched)), compareDecisions(m.Movie.Profile, m.Rules.Delay, b, a, now))
	})
	return out
}
