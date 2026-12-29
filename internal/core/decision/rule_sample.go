// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/NotSampleSpecification.cs

package decision

import (
	"strings"
)

// SampleRule refuses a small release named a sample.
type SampleRule struct{}

func (SampleRule) Check(s Snapshot, c Candidate) *Rejection {
	if strings.Contains(strings.ToLower(c.Indexer.Title), "sample") && c.Indexer.Size < 70<<20 {
		return reject("sample")
	}
	return nil
}
