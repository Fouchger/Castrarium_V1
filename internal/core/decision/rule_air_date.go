// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/AirDateSpecification.cs

package decision

import (
	"github.com/Fouchger/Castrarium/internal/core/media"
	"time"
)

// AirDateRule refuses a release published before its episode aired, where a release profile asks for that.
type AirDateRule struct{}

func (AirDateRule) Check(s Snapshot, c Candidate) *Rejection {
	if c.Target.Kind != media.Series {
		return nil
	}
	restricted, grace := false, 0
	for _, p := range s.releaseProfiles(c) {
		if p.AirDateRestriction && (!restricted || p.AirDateGracePeriod > grace) {
			restricted, grace = true, p.AirDateGracePeriod
		}
	}
	if !restricted {
		return nil
	}
	for _, item := range s.covered(c) {
		aired, err := time.Parse("2006-01-02", item.AirDate)
		if err != nil {
			return reject("no air date available")
		}
		if c.Indexer.PublishDate.Before(aired.Add(time.Duration(grace) * time.Hour)) {
			return reject("published before the episode aired")
		}
	}
	return nil
}
