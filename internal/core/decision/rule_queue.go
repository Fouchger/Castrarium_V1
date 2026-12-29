// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/QueueSpecification.cs

package decision

// QueueRule refuses what a download already on its way covers as well or better.
type QueueRule struct{}

func (QueueRule) Check(s Snapshot, c Candidate) *Rejection {
	next := offered(c)
	for _, item := range s.covered(c) {
		if item.Queued == nil {
			continue
		}
		if held := s.held("the release in the queue", *item.Queued, next); held != "" {
			return reject(held)
		}
	}
	return nil
}
