// The checks behind Connect's Health Issue and Health Restored triggers,
// after Sonarr's HealthCheck service, for what Castrarium itself runs.

package httpapi

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/mediamanage"
	"github.com/jackc/pgx/v5/pgxpool"
)

var health struct {
	sync.Mutex
	failing map[string]connect.Health
}

// healthChanges compares what fails now with what failed before.
func healthChanges(before, now map[string]connect.Health) (issues, restored []connect.Health) {
	for source, h := range now {
		if old, ok := before[source]; !ok || old.Message != h.Message {
			issues = append(issues, h)
		}
	}
	for source, h := range before {
		if _, ok := now[source]; !ok {
			restored = append(restored, h)
		}
	}
	bySource := func(a, b connect.Health) int { return strings.Compare(a.Source, b.Source) }
	slices.SortFunc(issues, bySource)
	slices.SortFunc(restored, bySource)
	return issues, restored
}

func healthFailures(ctx context.Context, pool *pgxpool.Pool) map[string]connect.Health {
	out := map[string]connect.Health{}
	add := func(source, message string, warning bool) {
		out[source] = connect.Health{Source: source, Message: message, Warning: warning}
	}
	var folders []string
	rows, err := pool.Query(ctx, `SELECT path FROM root_folder WHERE media_type IN ('movie', 'tv') ORDER BY path`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var path string
			if rows.Scan(&path) != nil {
				continue
			}
			if info, err := os.Stat(path); err != nil || !info.IsDir() {
				folders = append(folders, path)
			}
		}
	}
	if len(folders) > 0 {
		add("RootFolderCheck", "Missing root folder: "+strings.Join(folders, ", "), false)
	}
	if bin := mediamanage.Current().RecycleBin; bin != "" {
		if info, err := os.Stat(bin); err != nil || !info.IsDir() {
			add("RecyclingBinCheck", "Unable to use the recycling bin folder: "+bin, true)
		}
	}
	// The download client matters once something is monitored.
	var monitored bool
	if pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM movie_library WHERE monitored)
		OR EXISTS (SELECT 1 FROM series_library WHERE monitored)`).Scan(&monitored) == nil && monitored {
		if !vpnTunnelHealthy(ctx) {
			add("VpnCheck", "The VPN tunnel is down, so nothing can be downloaded", false)
		}
		client, err := qbittorrentClient(ctx)
		if err == nil {
			_, err = client.ListTorrents(ctx, radarrDownloadCategory)
		}
		if err != nil {
			add("DownloadClientCheck", "Unable to communicate with qBittorrent", false)
		}
	}
	return out
}

// CheckHealth publishes what has started or stopped failing.
func CheckHealth(ctx context.Context, pool *pgxpool.Pool) {
	now := healthFailures(ctx, pool)
	health.Lock()
	issues, restored := healthChanges(health.failing, now)
	health.failing = now
	health.Unlock()
	for _, h := range issues {
		connect.Publish(pool, connect.Event{Trigger: connect.OnHealthIssue, Health: h, Title: "Health Check Failure", Message: h.Message})
	}
	for _, h := range restored {
		connect.Publish(pool, connect.Event{Trigger: connect.OnHealthRestored, Health: h, Title: "Health Check Restored",
			Message: "The following issue is now resolved: " + h.Message})
	}
}

