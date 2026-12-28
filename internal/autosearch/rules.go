// The delay profile, release profile and size rules movies and episodes
// share.
// Ported from Sonarr (GPL-3.0), https://github.com/Sonarr/Sonarr:
// src/NzbDrone.Core/DecisionEngine/Specifications. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package autosearch

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/Fouchger/Castrarium/internal/models"
)

// Rules are the delay and release profiles that apply to one movie or
// series. The zero value restricts nothing.
type Rules struct {
	Delay   models.DelayProfile
	Release []models.ReleaseProfile
	Tags    []int
}

func loadRules(ctx context.Context, pool *pgxpool.Pool, mediaType string, tags []int) (Rules, error) {
	rules := Rules{Tags: tags}
	delays, err := db.ListDelayProfiles(ctx, pool, mediaType)
	if err != nil {
		return rules, err
	}
	rules.Delay = models.BestDelayProfile(delays, tags)
	rules.Release, err = db.ListReleaseProfiles(ctx, pool, mediaType)
	return rules, err
}

func (r Rules) releaseProfiles(indexerID int) []models.ReleaseProfile {
	return models.EnabledReleaseProfiles(r.Release, r.Tags, indexerID)
}

// releaseProblems are what is wrong with a release itself: its quality, size
// and terms.
func (r Rules) releaseProblems(p models.QualityProfile, d Decision) []string {
	var out []string
	if !p.Allowed(d.Quality) {
		out = append(out, fmt.Sprintf("%s is not wanted in profile", d.Quality))
	}
	if problem := p.SizeProblem(d.Quality, d.Release.Size, d.Runtime); problem != "" {
		out = append(out, problem)
	}
	return append(out, models.TermProblems(r.releaseProfiles(d.IndexerID), d.Release.Title)...)
}

// delayProblem is Sonarr's DelaySpecification. There is no pending queue: the
// next periodic search finds the release again, older.
func (r Rules) delayProblem(p models.QualityProfile, d Decision, revisionUpgrade bool, now time.Time) string {
	delay := r.Delay.Delay(d.Protocol)
	preferred := d.Protocol == r.Delay.PreferredProtocol
	switch {
	case delay == 0,
		preferred && revisionUpgrade,
		preferred && r.Delay.BypassIfHighestQuality && p.Rank(d.Quality) == p.HighestAllowedRank(),
		now.Sub(d.Release.PublishDate) >= time.Duration(delay)*time.Minute:
		return ""
	}
	return "Waiting for better quality release"
}

// freeSpaceProblem is Sonarr's FreeSpaceSpecification. free is 0 when unknown.
func freeSpaceProblem(free, size int64) string {
	s := mediamanage.Current()
	if s.SkipFreeSpaceCheckWhenGrabbing || free <= 0 || size < free-int64(s.MinimumFreeSpaceWhenImporting)<<20 {
		return ""
	}
	return "Importing after download will exceed available disk space"
}

// seasonPackProblem is Sonarr's season pack upgrade rule: how many of a
// pack's episodes it must be an upgrade for.
func seasonPackProblem(p models.QualityProfile, season []models.Episode, next FileState) string {
	s := mediamanage.Current()
	upgrades := 0
	for _, e := range season {
		if !e.HasFile || cutoffNotMet(p, FileState{Quality: e.FileQuality}, next) && upgradeProblem(p, FileState{Quality: e.FileQuality}, next) == "" {
			upgrades++
		}
	}
	needed := 100.0
	switch s.SeasonPackUpgrade {
	case "threshold":
		needed = s.SeasonPackUpgradeThreshold
	case "any":
		needed = 0
	}
	if len(season) > 0 && (upgrades == 0 || float64(upgrades)*100/float64(len(season)) < needed) {
		return fmt.Sprintf("Season pack upgrades %d of %d episodes, less than the season pack upgrade setting allows", upgrades, len(season))
	}
	return ""
}
