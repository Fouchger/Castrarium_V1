// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/TorrentSeedingSpecification.cs. Unlike Sonarr, a release with no seeder count is
// refused too (#528).

package decision

import (
	"fmt"
	"github.com/Fouchger/Castrarium/internal/models"
)

// SeedersRule refuses a torrent with too few seeders.
type SeedersRule struct{}

func (SeedersRule) Check(s Snapshot, c Candidate) *Rejection {
	if s.protocol(c) != models.IndexerProtocolTorrent {
		return nil
	}
	minimum := s.Indexers[c.Indexer.ID].MinimumSeeders
	if c.Indexer.Seeders == nil {
		return reject(fmt.Sprintf("unknown seeders, minimum %d", minimum))
	}
	if *c.Indexer.Seeders < minimum {
		return reject(fmt.Sprintf("not enough seeders: %d, minimum %d", *c.Indexer.Seeders, minimum))
	}
	return nil
}
