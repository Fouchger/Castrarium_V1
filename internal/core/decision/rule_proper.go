// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/RssSync/ProperSpecification.cs

package decision

import (
	"time"
)

// ProperRule limits what is fetched unasked because it is a proper or repack.
type ProperRule struct{}

func (ProperRule) Check(s Snapshot, c Candidate) *Rejection {
	if s.UserInvoked || s.Settings.PropersAndRepacks == "doNotPrefer" {
		return nil
	}
	next := offered(c)
	for _, item := range s.covered(c) {
		if item.File == nil || !s.revisionUpgrade(*item.File, next) {
			continue
		}
		if s.Settings.PropersAndRepacks == "doNotUpgrade" {
			return reject("proper downloading is disabled")
		}
		if added := item.File.Added; !added.IsZero() && added.Before(s.Now.Add(-7*24*time.Hour)) {
			return reject("proper for a file more than a week old")
		}
	}
	return nil
}
