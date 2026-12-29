// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/FullSeasonSpecification.cs

package decision

import (
	"github.com/Fouchger/Castrarium/internal/core/media"
	"github.com/Fouchger/Castrarium/internal/models"
	"slices"
	"time"
)

// FullSeasonRule refuses a season pack before all its episodes have aired, unless every release profile which applies
// allows it.
type FullSeasonRule struct{}

func (FullSeasonRule) Check(s Snapshot, c Candidate) *Rejection {
	if c.Target.Kind != media.Series || !c.Parsed.FullSeason {
		return nil
	}
	profiles := s.releaseProfiles(c)
	if len(profiles) > 0 && !slices.ContainsFunc(profiles, func(p models.ReleaseProfile) bool { return !p.AllowSeasonPackWithoutAllEpisodesAired }) {
		return nil
	}
	for _, item := range s.covered(c) {
		if aired, err := time.Parse("2006-01-02", item.AirDate); err != nil || aired.After(s.Now.Add(24*time.Hour)) {
			return reject("not all episodes of the season have aired")
		}
	}
	return nil
}
