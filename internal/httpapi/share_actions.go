package httpapi

import (
	"context"
	"path/filepath"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
)

// keepTorrentFiles stops qBittorrent deleting files when a share limit is
// reached, whether that was set globally or on a category.
func keepTorrentFiles(ctx context.Context, client *qbittorrent.Client) {
	if changed, err := client.DisableFileRemoval(ctx); err != nil {
		applog.Warnf("Downloads", "checking qbittorrent's share action: %v", err)
	} else if changed {
		applog.Warnf("Downloads", "qbittorrent was set to delete files at a share limit; it now stops the torrent instead")
	}

	path := qbittorrent.CategoriesPath(filepath.Join(dockerctl.ProjectDir(), "appdata", "qbittorrent"))
	categories, err := qbittorrent.GetCategories(path)
	if err != nil {
		applog.Warnf("Downloads", "reading qbittorrent's categories: %v", err)
		return
	}
	if !qbittorrent.RemovesFiles(categories) {
		return
	}
	// qBittorrent reads the file only at startup, and overwrites it while running.
	status, statusErr := dockerctl.GetStatus(ctx, dockerctl.Qbittorrent)
	wasRunning := statusErr == nil && status.Running
	if wasRunning {
		if err := dockerctl.Stop(ctx, dockerctl.Qbittorrent); err != nil {
			applog.Warnf("Downloads", "stopping qbittorrent to fix its categories: %v", err)
			return
		}
	}
	if err := qbittorrent.SetCategories(path, categories); err != nil {
		applog.Warnf("Downloads", "saving qbittorrent's categories: %v", err)
	} else {
		applog.Warnf("Downloads", "a qbittorrent category deleted files at a share limit; it now stops the torrent instead")
	}
	if wasRunning {
		if err := dockerctl.Up(ctx, dockerctl.Qbittorrent); err != nil {
			applog.Warnf("Downloads", "restarting qbittorrent: %v", err)
		}
	}
}
