// Which releases of an episode may be grabbed, why the others may not, and in
// what order.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/DecisionEngine. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package autosearch

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
)

// EpisodeContext is what releases of one episode are judged against.
type EpisodeContext struct {
	Rules Rules
	// Episode carries its series' quality profile.
	Episode models.Episode
	// Season is every episode of the episode's season, for season packs.
	Season []models.Episode
	// FirstAired is the air date of the series' first episode, or "".
	FirstAired string
	// UserInvoked skips delay profiles, as a search the user asked for does.
	UserInvoked bool
	// FreeSpace of the series' root folder in bytes, or 0 when unknown.
	FreeSpace int64
}

// runtime is Sonarr's runtime of an episode: its own, else the series', else
// 45 for one aired with the pilot.
func (m EpisodeContext) runtime(e models.Episode) int {
	switch {
	case e.Runtime > 0:
		return e.Runtime
	case e.SeriesRuntime > 0:
		return e.SeriesRuntime
	case e.SeasonNumber == 1 && airedWithin(e.AirDate, m.FirstAired, 24*time.Hour):
		return 45
	}
	return 0
}

func airedWithin(a, b string, limit time.Duration) bool {
	x, errA := time.Parse("2006-01-02", a)
	y, errB := time.Parse("2006-01-02", b)
	return errA == nil && errB == nil && x.Sub(y).Abs() <= limit
}

// episodesOf are the episodes a release holds.
func (m EpisodeContext) episodesOf(pack bool) []models.Episode {
	if pack && len(m.Season) > 0 {
		return m.Season
	}
	return []models.Episode{m.Episode}
}

// airDateProblem is Sonarr's AirDateSpecification.
func airDateProblem(profiles []models.ReleaseProfile, episodes []models.Episode, published time.Time) string {
	restricted, grace := false, 0
	for _, p := range profiles {
		if p.AirDateRestriction && (!restricted || p.AirDateGracePeriod > grace) {
			restricted, grace = true, p.AirDateGracePeriod
		}
	}
	if !restricted {
		return ""
	}
	for _, e := range episodes {
		aired, err := time.Parse("2006-01-02", e.AirDate)
		if err != nil {
			return "No air date available"
		}
		if adjusted := aired.Add(time.Duration(grace) * time.Hour); published.Before(adjusted) {
			return fmt.Sprintf("Release date %s is before adjusted air date of %s (Air Date: %s. Grace period %d hours)",
				published.UTC().Format("2006-01-02 15:04"), adjusted.Format("2006-01-02 15:04"), e.AirDate, grace)
		}
	}
	return ""
}

// fullSeasonProblem is Sonarr's FullSeasonSpecification.
func fullSeasonProblem(profiles []models.ReleaseProfile, episodes []models.Episode, now time.Time) string {
	// Every profile that applies has to allow it.
	if len(profiles) > 0 && !slices.ContainsFunc(profiles, func(p models.ReleaseProfile) bool { return !p.AllowSeasonPackWithoutAllEpisodesAired }) {
		return ""
	}
	for _, e := range episodes {
		if aired, err := time.Parse("2006-01-02", e.AirDate); err != nil || aired.After(now.Add(24*time.Hour)) {
			return "Full season release rejected. All episodes haven't aired yet."
		}
	}
	return ""
}

func (m EpisodeContext) rejections(d Decision, now time.Time) []string {
	var out []string
	reject := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	profile := m.Episode.Profile
	next := FileState{d.Quality, d.Proper, d.Real}
	profiles := m.Rules.releaseProfiles(d.IndexerID)
	episodes := m.episodesOf(d.Pack)

	// There is no Usenet download client.
	if d.Protocol == models.IndexerProtocolUsenet {
		reject("Usenet is not enabled for this series")
	} else if !m.Rules.Delay.Enabled(d.Protocol) {
		reject("Torrent is not enabled for this series")
	}
	out = append(out, m.Rules.releaseProblems(profile, d)...)
	if m.Episode.HasFile {
		file := FileState{Quality: m.Episode.FileQuality}
		if !profile.UpgradeAllowed && profile.Rank(next.Quality) > profile.Rank(file.Quality) {
			reject("Existing file and the Quality profile does not allow upgrades")
		}
		if !cutoffNotMet(profile, file, next) {
			reject("Existing file meets cutoff: %s", profile.Cutoff)
		} else if upgradeProblem(profile, file, next) != "" {
			reject("Existing file on disk is of equal or higher preference: %s", file.Quality)
		}
	}
	if slices.ContainsFunc(rawDiscPatterns, func(p *regexp.Regexp) bool { return p.MatchString(d.Release.Title) }) {
		reject("Raw Bluray/DVD release")
	}
	if strings.Contains(strings.ToLower(d.Release.Title), "sample") && d.Release.Size < 70<<20 {
		reject("Sample")
	}
	if s := d.Release.Seeders; s != nil && *s < minimumSeeders {
		reject("Not enough seeders: %d. Minimum seeders: %d", *s, minimumSeeders)
	}
	if reason := airDateProblem(profiles, episodes, d.Release.PublishDate); reason != "" {
		reject("%s", reason)
	}
	if d.Pack {
		if reason := fullSeasonProblem(profiles, episodes, now); reason != "" {
			reject("%s", reason)
		}
		if reason := seasonPackProblem(profile, episodes, next); reason != "" {
			reject("%s", reason)
		}
	}
	if reason := freeSpaceProblem(m.FreeSpace, d.Release.Size); reason != "" {
		reject("%s", reason)
	}
	if len(out) == 0 && !m.UserInvoked {
		revision := m.Episode.HasFile && revisionUpgrade(profile, FileState{Quality: m.Episode.FileQuality}, next)
		if reason := m.Rules.delayProblem(profile, d, revision, now); reason != "" {
			reject("%s", reason)
		}
	}
	return out
}

// DecideEpisode judges the releases found for an episode, the preferred first
// and those not told to be the episode last.
func DecideEpisode(m EpisodeContext, candidates []Candidate) []Decision {
	now := time.Now()
	out := make([]Decision, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, m.decide(c, now))
	}
	m.sort(out, now)
	return out
}

func (m EpisodeContext) decide(c Candidate, now time.Time) Decision {
	tags := models.ReleaseTags(c.Release.Title, m.Episode.SeriesTitle)
	d := Decision{
		Candidate:    c,
		Quality:      models.ParseQuality(c.Release.Title),
		ReleaseGroup: models.ParseReleaseGroup(tags),
	}
	d.Proper, d.Real = models.ParseRevision(tags)
	matched, pack := episodeMatches(m.Episode.SeasonNumber, m.Episode.EpisodeNumber, c.Release.Title)
	d.Pack = pack
	for _, e := range m.episodesOf(pack) {
		d.Runtime += m.runtime(e)
	}
	switch {
	case !titleMatches(m.Episode.SeriesTitle, c.Release.Title):
		d.Rejections = []string{"Unknown Series"}
	case !matched && pack:
		d.Rejections = []string{"Wrong season"}
	case !matched:
		d.Rejections = []string{"Wrong episode"}
	default:
		d.MovieMatched, d.Rejections = true, m.rejections(d, now)
	}
	return d
}

// sort orders decisions the preferred first. A single episode goes before a
// season pack, which cannot be imported yet (#289).
func (m EpisodeContext) sort(out []Decision, now time.Time) {
	slices.SortStableFunc(out, func(a, b Decision) int {
		return cmp.Or(
			cmp.Compare(boolInt(b.MovieMatched), boolInt(a.MovieMatched)),
			cmp.Compare(boolInt(a.Pack), boolInt(b.Pack)),
			compareDecisions(m.Episode.Profile, m.Rules.Delay, b, a, now),
		)
	})
}
