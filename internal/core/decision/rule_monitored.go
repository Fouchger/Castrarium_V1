// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/RssSync/MonitoredEpisodeSpecification.cs

package decision

// MonitoredRule fetches unasked only what is monitored.
type MonitoredRule struct{}

func (MonitoredRule) Check(s Snapshot, c Candidate) *Rejection {
	if s.UserInvoked {
		return nil
	}
	for _, item := range s.covered(c) {
		if !item.Monitored {
			return reject("not monitored")
		}
	}
	return nil
}
