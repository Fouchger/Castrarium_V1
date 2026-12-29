// Ported from Sonarr (f8e9c8e), src/NzbDrone.Core/DecisionEngine/Specifications/BlocklistSpecification.cs

package decision

import (
	"regexp"
	"strings"
)

var btihPattern = regexp.MustCompile(`(?i)xt=urn:btih:([0-9a-f]{40})(?:&|$)`)

// releaseHash is the release's torrent hash in lower case, or "".
func releaseHash(r Indexer) string {
	if r.InfoHash != "" {
		return strings.ToLower(r.InfoHash)
	}
	if m := btihPattern.FindStringSubmatch(r.MagnetURL); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// BlocklistRule refuses a release which failed before.
type BlocklistRule struct{}

func (BlocklistRule) Check(s Snapshot, c Candidate) *Rejection {
	hash := releaseHash(c.Indexer)
	for _, b := range s.Blocklist {
		if hash != "" && b.TorrentHash != "" {
			if strings.EqualFold(hash, b.TorrentHash) {
				return reject("release is blocklisted")
			}
			continue
		}
		if strings.EqualFold(b.SourceTitle, c.Indexer.Title) &&
			(b.IndexerName == "" || strings.EqualFold(b.IndexerName, s.Indexers[c.Indexer.ID].Name)) {
			return reject("release is blocklisted")
		}
	}
	return nil
}
