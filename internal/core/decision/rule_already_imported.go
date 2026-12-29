// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/AlreadyImportedSpecification.cs

package decision

import (
	"github.com/Fouchger/Castrarium/internal/models"
	"slices"
	"strings"
)

// AlreadyImportedRule refuses to fetch again what was imported at another quality than it was grabbed as, which
// would otherwise be grabbed for ever.
type AlreadyImportedRule struct{}

func (AlreadyImportedRule) Check(s Snapshot, c Candidate) *Rejection {
	for _, item := range s.covered(c) {
		if item.File == nil {
			return nil
		}
	}
	mine := func(h models.DownloadHistoryEntry) bool {
		id := h.EpisodeID
		if c.Target.MovieID > 0 {
			id = h.MovieID
		}
		return slices.ContainsFunc(s.covered(c), func(i Item) bool { return i.ID == id })
	}
	i := slices.IndexFunc(s.History, func(h models.DownloadHistoryEntry) bool {
		return h.EventType == models.DownloadEventGrabbed && mine(h)
	})
	if i < 0 {
		return nil
	}
	grabbed := s.History[i]
	j := slices.IndexFunc(s.History, func(h models.DownloadHistoryEntry) bool {
		return h.EventType == models.DownloadEventImported && h.TorrentHash == grabbed.TorrentHash && mine(h)
	})
	if j < 0 || s.History[j].Quality == grabbed.Quality {
		return nil
	}
	if hash := releaseHash(c.Indexer); hash != "" && strings.EqualFold(hash, grabbed.TorrentHash) ||
		strings.EqualFold(c.Indexer.Title, grabbed.SourceTitle) {
		return reject("already grabbed and imported")
	}
	return nil
}
