// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/RssSync/DelaySpecification.cs

package decision

import (
	"time"
)

// DelayRule holds a release back for the delay profile, for a better one to turn up. Its rejection is temporary.
type DelayRule struct{}

func (DelayRule) Check(s Snapshot, c Candidate) *Rejection {
	protocol := s.protocol(c)
	delay := s.Delay.Delay(protocol)
	if s.UserInvoked || delay == 0 || s.Now.Sub(c.Indexer.PublishDate) >= time.Duration(delay)*time.Minute {
		return nil
	}
	if protocol == s.Delay.PreferredProtocol {
		if s.Delay.BypassIfHighestQuality && s.Profile.Rank(c.Parsed.Quality.Name) == s.Profile.HighestAllowedRank() {
			return nil
		}
		for _, item := range s.covered(c) {
			if item.File != nil && s.revisionUpgrade(*item.File, offered(c)) {
				return nil
			}
		}
	}
	return &Rejection{Reason: "waiting for a better release", Temporary: true}
}
