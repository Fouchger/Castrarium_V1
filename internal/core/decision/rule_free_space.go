// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/FreeSpaceSpecification.cs

package decision

// FreeSpaceRule refuses what the root folder has no room for.
type FreeSpaceRule struct{}

func (FreeSpaceRule) Check(s Snapshot, c Candidate) *Rejection {
	if s.Settings.SkipFreeSpaceCheck || s.FreeSpace <= 0 {
		return nil
	}
	if c.Indexer.Size >= s.FreeSpace-int64(s.Settings.MinimumFreeSpaceMB)<<20 {
		return reject("importing it would exceed the free disk space")
	}
	return nil
}
