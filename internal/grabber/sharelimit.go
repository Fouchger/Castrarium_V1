package grabber

import (
	"context"
	"log"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
)

// shareLimitScanInterval -- longer than the cross-seed scan (#389), since
// ratio/seeding-time crossing a limit is a slow, gradual thing, unlike a
// freshly finished download needing a cross-seed check promptly.
const shareLimitScanInterval = 5 * time.Minute

// StartShareLimitScan runs the share-limit/cleanup engine's (#390)
// periodic scan on a ticker until ctx is canceled.
func (a *App) StartShareLimitScan(ctx context.Context) {
	ticker := time.NewTicker(shareLimitScanInterval)
	defer ticker.Stop()
	for {
		a.scanShareLimits(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) scanShareLimits(ctx context.Context) {
	client, err := a.qbittorrentClient(ctx)
	if err != nil {
		return // qbittorrent not reachable right now; try again next scan
	}
	rules, err := db.ListTrackerRules(ctx, a.DB)
	if err != nil {
		log.Printf("grabber: share-limit: listing rules: %v", err)
		return
	}
	if len(rules) == 0 {
		return // nothing configured; qbittorrent's own per-category limits are the only ones in effect
	}
	rulesByIndexer := make(map[int]db.TrackerRule, len(rules))
	for _, r := range rules {
		rulesByIndexer[r.IndexerID] = r
	}

	torrents, err := client.ListTorrents(ctx, "")
	if err != nil {
		log.Printf("grabber: share-limit: listing torrents: %v", err)
		return
	}

	for _, t := range torrents {
		if t.Progress < 1 {
			continue // still downloading: nothing to seed-limit yet
		}
		history, err := db.FindGrabbedHistoryByHash(ctx, a.DB, t.Hash)
		if err != nil || history.TorrentHash == "" {
			continue
		}
		indexer, err := db.GetIndexerByName(ctx, a.DB, history.IndexerName)
		if err != nil {
			continue
		}
		rule, ok := rulesByIndexer[indexer.ID]
		if !ok || !ruleCrossed(rule, t) {
			continue
		}
		a.applyShareLimitAction(ctx, client, t, rule)
	}
}

// ruleCrossed reports whether t has crossed rule's ratio or seeding-time
// limit. A nil limit field means that dimension isn't checked.
func ruleCrossed(rule db.TrackerRule, t qbittorrent.Torrent) bool {
	if rule.RatioLimit != nil && t.Ratio >= *rule.RatioLimit {
		return true
	}
	if rule.SeedingTimeLimitMinutes != nil && t.SeedingTime/60 >= int64(*rule.SeedingTimeLimitMinutes) {
		return true
	}
	return false
}

// applyShareLimitAction pauses or removes t once it's crossed its tracker's
// rule. "remove" is downgraded to a torrent-only removal (data kept) --
// never deleteFiles=true -- whenever this torrent's data is also relied on
// by a torrent cross-seeded onto another tracker (db.HasGrabbedCrossSeed):
// the one thing qBittorrent's own per-category limits structurally can't
// check before deleting.
func (a *App) applyShareLimitAction(ctx context.Context, client *qbittorrent.Client, t qbittorrent.Torrent, rule db.TrackerRule) {
	if rule.ShareLimitAction != db.ShareLimitActionRemove {
		if err := client.PauseTorrent(ctx, t.Hash); err != nil {
			log.Printf("grabber: share-limit: pausing %q: %v", t.Name, err)
		}
		return
	}

	sharedElsewhere, err := db.HasGrabbedCrossSeed(ctx, a.DB, t.Hash)
	if err != nil {
		log.Printf("grabber: share-limit: checking cross-seed state for %q: %v", t.Name, err)
		return
	}
	if sharedElsewhere {
		log.Printf("grabber: share-limit: %q is still relied on by a cross-seeded copy on another tracker; removing the torrent only, keeping its data", t.Name)
		if err := client.DeleteTorrent(ctx, t.Hash, false); err != nil {
			log.Printf("grabber: share-limit: removing %q: %v", t.Name, err)
		}
		return
	}
	if err := client.DeleteTorrent(ctx, t.Hash, true); err != nil {
		log.Printf("grabber: share-limit: removing %q: %v", t.Name, err)
	}
}
