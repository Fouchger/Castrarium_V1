package httpapi

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/embysync"
	"github.com/Fouchger/Castrarium/internal/jellyfinsync"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/plexsync"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// refreshUnlessConnected refreshes the media server of Settings > Media
// Server, unless a connection which wants this import updates the same one.
func refreshUnlessConnected(ctx context.Context, pool *pgxpool.Pool, mediaType, path string, event connect.Event) {
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		return
	}
	connections, err := connect.List(ctx, pool)
	if err != nil {
		applog.Warnf("Connect", "listing connections: %v", err)
	}
	for _, c := range connections {
		if !c.Wants(event) {
			continue
		}
		switch settings.MediaServerType {
		case models.MediaServerTypeJellyfin:
			if c.SameMediaBrowser(settings.Jellyfin.URL) {
				return
			}
		case models.MediaServerTypeEmby:
			if c.SameMediaBrowser(settings.Emby.URL) {
				return
			}
		default:
			if c.SamePlex(settings.Plex.IP, settings.Plex.Port) {
				return
			}
		}
	}
	refreshMediaServerPath(ctx, pool, mediaType, path)
}

// seriesImportRefresh is the event a series import's refresh is for.
func seriesImportRefresh(ctx context.Context, pool *pgxpool.Pool, series models.SeriesLibraryEntry) connect.Event {
	return connect.Event{Trigger: connect.OnDownload, Kind: connect.Series, Media: connectSeries(ctx, pool, series)}
}

// refreshMediaServerPath asks whichever media server is configured to
// rescan the folder a completed import just wrote to (#296 generalizes this
// from plexsync.RefreshPath, which stays Plex-only and unchanged; #297 adds
// the Emby branch the same way).
func refreshMediaServerPath(ctx context.Context, pool *pgxpool.Pool, mediaType, path string) {
	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		return
	}
	switch settings.MediaServerType {
	case models.MediaServerTypeJellyfin:
		jellyfinsync.RefreshPath(ctx, pool, mediaType, path)
	case models.MediaServerTypeEmby:
		embysync.RefreshPath(ctx, pool, mediaType, path)
	default:
		plexsync.RefreshPath(ctx, pool, mediaType, path)
	}
}
