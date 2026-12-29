// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/UpgradeDiskSpecification.cs and UpgradableSpecification.cs

package decision

import (
	"fmt"
	"github.com/Fouchger/Castrarium/internal/core/media"
)

// UpgradeDiskRule keeps files which the release would not improve. A season pack may be judged by how many of its
// episodes it improves; any other release has to improve every file it replaces.
type UpgradeDiskRule struct{}

func (UpgradeDiskRule) Check(s Snapshot, c Candidate) *Rejection {
	items, next := s.covered(c), offered(c)
	pack := c.Target.Kind == media.Series && c.Parsed.FullSeason
	better, reason := 0, ""
	for _, item := range items {
		if item.File == nil {
			better++
			continue
		}
		if held := s.held("the existing file", *item.File, next); held != "" {
			reason = held
		} else {
			better++
		}
	}
	switch {
	case reason == "":
		return nil
	case !pack:
		return reject(reason)
	}
	needed := 100.0
	switch s.Settings.SeasonPackUpgrade {
	case "threshold":
		needed = s.Settings.SeasonPackUpgradeThreshold
	case "any":
		needed = 0
	}
	if better > 0 && float64(better)*100/float64(len(items)) >= needed {
		return nil
	}
	return reject(fmt.Sprintf("the season pack improves %d of %d episodes, fewer than the setting requires", better, len(items)))
}
