// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/ProtocolSpecification.cs

package decision

import (
	"github.com/Fouchger/Castrarium/internal/models"
)

// ProtocolRule refuses a protocol which is off for the title, or has no download client.
type ProtocolRule struct{}

func (ProtocolRule) Check(s Snapshot, c Candidate) *Rejection {
	switch p := s.protocol(c); {
	case p == models.IndexerProtocolUsenet:
		return reject("there is no usenet download client")
	case !s.Delay.Enabled(p):
		return reject(p + " is not enabled for this title")
	}
	return nil
}
