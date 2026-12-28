package grabber

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	"time"

	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/httpapi"
	"github.com/Fouchger/Castrarium/internal/indexers"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
	"github.com/jackc/pgx/v5/pgxpool"
)

// cardigannSettings mirrors internal/httpapi's own unexported type of the
// same name -- what a Cardigann-backed Indexer row stores in its opaque
// `settings` JSONB column (see db.Indexer's own doc comment). Duplicated
// rather than exported from httpapi: internal/grabber already imports
// internal/httpapi for SearchIndexer, so httpapi can't import grabber back
// without a cycle, and this is the only other place that needs it.
type cardigannSettings struct {
	CatalogID   string            `json:"catalogId"`
	UseCfsolver bool              `json:"useCfsolver"`
	Config      map[string]string `json:"config,omitempty"`
}

func cardigannSettingsOf(ix db.Indexer) cardigannSettings {
	var s cardigannSettings
	_ = json.Unmarshal(ix.Settings, &s)
	return s
}

// crossSeedCategory tags a torrent this engine itself injected, so the next
// scan never mistakes an already-cross-seeded torrent for a new source to
// cross-seed again.
const crossSeedCategory = "cross-seed"

// crossSeedScanInterval mirrors download_monitor.go's own polling cadence
// (2 minutes) -- there's no push-based trigger from the grab paths yet (see
// this file's own package doc), so a torrent is cross-seeded within one
// interval of being grabbed by any path: a manual grab, auto-search, or
// the IRC engine (#391).
const crossSeedScanInterval = 2 * time.Minute

// sizeToleranceBytes allows for the tiny metadata differences (a few bytes
// of tracker-added padding/comment fields) some trackers' own .torrent
// files carry even for byte-identical content, while still rejecting a
// clearly different release.
const sizeToleranceBytes = 1024

// crossSeedInjectionEnabled is off until the matching compares file lists and
// injects into a folder of its own (design/download-pipeline.md, section 5.6):
// matching on size alone can attach a torrent to the wrong data and download
// over it (#669).
const crossSeedInjectionEnabled = false

// StartCrossSeedScan runs the cross-seed engine's periodic scan (#389) on
// a ticker until ctx is canceled. Deliberately polling rather than a push
// from the grab paths in internal/httpapi (a different process, cmd/server)
// enqueuing a job: this keeps the Grabber module fully self-contained,
// needing no changes to the main app's existing, already-tested grab flow.
func (a *App) StartCrossSeedScan(ctx context.Context) {
	if !crossSeedInjectionEnabled {
		log.Print("grabber: cross-seed: turned off until the matching is rebuilt (#669)")
		return
	}
	ticker := time.NewTicker(crossSeedScanInterval)
	defer ticker.Stop()
	for {
		a.scanForCrossSeeds(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) scanForCrossSeeds(ctx context.Context) {
	client, err := a.qbittorrentClient(ctx)
	if err != nil {
		return // qbittorrent not reachable right now; try again next scan
	}
	torrents, err := client.ListTorrents(ctx, "")
	if err != nil {
		log.Printf("grabber: cross-seed: listing torrents: %v", err)
		return
	}

	indexerList, err := db.ListIndexers(ctx, a.DB)
	if err != nil {
		log.Printf("grabber: cross-seed: listing indexers: %v", err)
		return
	}

	for _, t := range torrents {
		if t.Progress < 1 || t.Category == crossSeedCategory {
			continue
		}
		a.crossSeedOne(ctx, client, t, indexerList)
	}
}

// crossSeedOne attempts to cross-seed one already-finished torrent t
// against every other configured indexer, skipping any (source, indexer)
// pair already attempted (see db.HasCrossSeedAttempt).
func (a *App) crossSeedOne(ctx context.Context, client *qbittorrent.Client, t qbittorrent.Torrent, indexerList []db.Indexer) {
	// Only a torrent this app itself grabbed carries the release title and
	// source indexer cross-seeding needs; a manually-added torrent is left
	// alone rather than guessed at.
	history, err := db.FindGrabbedHistoryByHash(ctx, a.DB, t.Hash)
	if err != nil || history.TorrentHash == "" {
		return
	}
	sourceIndexer, err := db.GetIndexerByName(ctx, a.DB, history.IndexerName)
	if err != nil {
		return
	}

	for _, ix := range indexerList {
		if !ix.Enabled || ix.ID == sourceIndexer.ID {
			continue
		}
		if attempted, err := db.HasCrossSeedAttempt(ctx, a.DB, t.Hash, ix.ID); err != nil || attempted {
			continue
		}
		a.tryCrossSeedMatch(ctx, client, t, ix)
	}
}

// tryCrossSeedMatch searches one indexer for t's release and, on a
// confident match, injects it pointed at t's own data instead of
// downloading it again. Always records the attempt (hit or miss).
func (a *App) tryCrossSeedMatch(ctx context.Context, client *qbittorrent.Client, t qbittorrent.Torrent, ix db.Indexer) {
	ixID := ix.ID
	releases, err := httpapi.SearchIndexer(ctx, a.DB, ix, t.Name, nil, indexers.SearchParams{})
	if err != nil {
		_ = db.RecordCrossSeedMatch(ctx, a.DB, t.Hash, &ixID, nil, db.CrossSeedStatusRejected)
		return
	}

	match := bestCrossSeedMatch(releases, t.Size)
	if match == nil {
		_ = db.RecordCrossSeedMatch(ctx, a.DB, t.Hash, &ixID, nil, db.CrossSeedStatusNoMatch)
		return
	}

	savepath := filepath.Dir(t.ContentPath)
	if err := injectCrossSeed(ctx, a.DB, client, ix, *match, savepath); err != nil {
		log.Printf("grabber: cross-seed: injecting match from %s for %q: %v", ix.Name, t.Name, err)
		_ = db.RecordCrossSeedMatch(ctx, a.DB, t.Hash, &ixID, nil, db.CrossSeedStatusRejected)
		return
	}
	_ = db.RecordCrossSeedMatch(ctx, a.DB, t.Hash, &ixID, &match.GUID, db.CrossSeedStatusGrabbed)
}

// bestCrossSeedMatch picks the first release within sizeToleranceBytes of
// sourceSize -- conservative by design (see this file's own package doc):
// a release list is usually small, and anything further than a byte-for-
// byte size match is more likely a different cut/edition than the exact
// same data.
func bestCrossSeedMatch(releases []indexers.Release, sourceSize int64) *indexers.Release {
	for i := range releases {
		diff := releases[i].Size - sourceSize
		if diff < 0 {
			diff = -diff
		}
		if diff <= sizeToleranceBytes {
			return &releases[i]
		}
	}
	return nil
}

// injectCrossSeed hands rel to qbittorrent pointed at savepath instead of
// its category's normal download path, branching on ix.Implementation the
// same way internal/httpapi.sendReleaseToQbittorrent does: a login-gated
// Cardigann indexer's download link needs Castrarium's own session to
// fetch (#384), which qbittorrent's own URL-fetch has no way to do.
func injectCrossSeed(ctx context.Context, pool *pgxpool.Pool, client *qbittorrent.Client, ix db.Indexer, rel indexers.Release, savepath string) error {
	if ix.Implementation != models.IndexerImplementationCardigann {
		return client.AddTorrentAtPath(ctx, rel.DownloadURL, crossSeedCategory, savepath)
	}

	settings := cardigannSettingsOf(ix)
	def, err := cardigann.LoadByID(settings.CatalogID)
	if err != nil {
		return err
	}
	if def.Login == nil {
		return client.AddTorrentAtPath(ctx, rel.DownloadURL, crossSeedCategory, savepath)
	}
	proxy, err := db.ResolveIndexerProxyConfig(ctx, pool, ix)
	if err != nil {
		return err
	}
	data, err := cardigann.FetchAuthenticated(ctx, def, settings.Config, rel.DownloadURL, proxy)
	if err != nil {
		return err
	}
	return client.AddTorrentFileAtPath(ctx, filenameForRelease(rel), data, crossSeedCategory, savepath)
}

func filenameForRelease(rel indexers.Release) string {
	if rel.Title != "" {
		return rel.Title + ".torrent"
	}
	return "release.torrent"
}
