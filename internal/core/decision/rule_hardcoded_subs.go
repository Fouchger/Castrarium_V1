// Ported from Radarr (1652275), src/NzbDrone.Core/DecisionEngine/Specifications/HardcodeSubsSpecification.cs

package decision

// HardcodedSubsRule refuses subtitles burnt into the picture.
type HardcodedSubsRule struct{}

func (HardcodedSubsRule) Check(s Snapshot, c Candidate) *Rejection {
	if subs := c.Parsed.HardcodedSubs; subs != "" && !s.Settings.AllowHardcodedSubs {
		return reject("hardcoded subtitles: " + subs)
	}
	return nil
}
