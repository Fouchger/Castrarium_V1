// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/QualityAllowedByProfileSpecification.cs

package decision

// QualityRule refuses a quality the profile does not want.
type QualityRule struct{}

func (QualityRule) Check(s Snapshot, c Candidate) *Rejection {
	if q := c.Parsed.Quality.Name; !s.Profile.Allowed(q) {
		return reject(q + " is not wanted in the profile")
	}
	return nil
}
