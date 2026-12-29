// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/ReleaseRestrictionsSpecification.cs

package decision

import (
	"github.com/Fouchger/Castrarium/internal/models"
)

// TermsRule applies the required and ignored words of the release profiles.
type TermsRule struct{}

func (TermsRule) Check(s Snapshot, c Candidate) *Rejection {
	if problems := models.TermProblems(s.releaseProfiles(c), c.Indexer.Title); len(problems) > 0 {
		return reject(problems[0])
	}
	return nil
}
