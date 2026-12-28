package grabber

import (
	"context"
	"log"
	"path/filepath"
	"strings"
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
	// Without both lists no data can be told safe to delete.
	downloadRoots, err := client.SavePaths(ctx)
	if err != nil {
		log.Printf("grabber: share-limit: listing save paths: %v", err)
		return
	}
	libraryRoots, err := a.libraryRoots(ctx)
	if err != nil {
		log.Printf("grabber: share-limit: listing root folders: %v", err)
		return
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
		a.applyShareLimitAction(ctx, client, t, rule, downloadRoots, libraryRoots)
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

// libraryRoots is every folder the library lives in: the registered root
// folders, and any a movie or series still points at.
func (a *App) libraryRoots(ctx context.Context) ([]string, error) {
	folders, err := db.ListRootFolders(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	movies, series, err := db.RootFolderUsage(ctx, a.DB)
	if err != nil {
		return nil, err
	}
	var roots []string
	for _, f := range folders {
		roots = append(roots, f.Path)
	}
	for path := range movies {
		roots = append(roots, path)
	}
	for path := range series {
		roots = append(roots, path)
	}
	return roots, nil
}

type shareAction int

const (
	pauseTorrent shareAction = iota
	removeKeepData
	removeWithData
)

// finishedTorrent is what decides a finished torrent's fate.
type finishedTorrent struct {
	contentPath string
	imported    bool // its files are in the library
	shared      bool // a cross-seeded torrent uses the same data
}

// shareLimitAction is what to do with a torrent which has crossed rule. Data
// is deleted only when it has been imported, no other torrent relies on it, and
// it lies in a download folder and clear of every library folder
// (design/download-pipeline.md, section 7). A torrent not yet imported is
// never removed, as it could then not be imported.
func shareLimitAction(rule db.TrackerRule, t finishedTorrent, downloadRoots, libraryRoots []string) shareAction {
	if rule.ShareLimitAction != db.ShareLimitActionRemove || !t.imported {
		return pauseTorrent
	}
	if t.shared || t.contentPath == "" {
		return removeKeepData
	}
	for _, root := range libraryRoots {
		if root != "" && (within(root, t.contentPath) || within(t.contentPath, root)) {
			return removeKeepData
		}
	}
	for _, root := range downloadRoots {
		if within(root, t.contentPath) {
			return removeWithData
		}
	}
	return removeKeepData
}

// within reports whether path is dir or lies under it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// applyShareLimitAction carries out shareLimitAction for t. If any fact cannot
// be read, t is left alone until the next scan.
func (a *App) applyShareLimitAction(ctx context.Context, client *qbittorrent.Client, t qbittorrent.Torrent, rule db.TrackerRule, downloadRoots, libraryRoots []string) {
	imported, err := db.HasImportedHistory(ctx, a.DB, t.Hash)
	if err != nil {
		log.Printf("grabber: share-limit: reading the history of %q: %v", t.Name, err)
		return
	}
	shared, err := db.HasGrabbedCrossSeed(ctx, a.DB, t.Hash)
	if err != nil {
		log.Printf("grabber: share-limit: checking cross-seed state for %q: %v", t.Name, err)
		return
	}
	switch shareLimitAction(rule, finishedTorrent{t.ContentPath, imported, shared}, downloadRoots, libraryRoots) {
	case pauseTorrent:
		err = client.PauseTorrent(ctx, t.Hash)
	case removeKeepData:
		log.Printf("grabber: share-limit: removing %q and keeping its data", t.Name)
		err = client.DeleteTorrent(ctx, t.Hash, false)
	case removeWithData:
		err = client.DeleteTorrent(ctx, t.Hash, true)
	}
	if err != nil {
		log.Printf("grabber: share-limit: %q: %v", t.Name, err)
	}
}
