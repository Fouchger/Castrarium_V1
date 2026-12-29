// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/AcceptableSizeSpecification.cs

package decision

// SizeRule holds a release to the quality's size per minute, over everything it delivers.
type SizeRule struct{}

func (SizeRule) Check(s Snapshot, c Candidate) *Rejection {
	runtime := 0
	for _, item := range s.covered(c) {
		if item.Runtime <= 0 {
			runtime = 0
			break
		}
		runtime += item.Runtime
	}
	if problem := s.Profile.SizeProblem(c.Parsed.Quality.Name, c.Indexer.Size, runtime); problem != "" {
		return reject(problem)
	}
	return nil
}
