// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/MultiSeasonSpecification.cs

package decision

// MultiSeasonRule refuses packs of several seasons, which cannot be imported.
type MultiSeasonRule struct{}

func (MultiSeasonRule) Check(s Snapshot, c Candidate) *Rejection {
	if c.Parsed.MultiSeason {
		return reject("multi-season releases are not supported")
	}
	return nil
}
