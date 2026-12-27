package grabber

import (
	"context"
	"fmt"
	"os"

	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
)

// qbtWebUIURLEnv is where docker-compose.yml's grabber service points this
// at qbittorrent's WebUI (reusing gluetun's hostname, the same way the app
// container's own qbittorrentClient does — see
// internal/httpapi/grab_handlers.go).
const qbtWebUIURLEnv = "QBT_WEBUI_URL"

// qbittorrentClient logs into qbittorrent's WebUI using the same saved
// credentials (internal/downloaders.GetQbittorrentSettings, read from the
// read-only /workspace mount) the app container itself uses.
func (a *App) qbittorrentClient(ctx context.Context) (*qbittorrent.Client, error) {
	baseURL := os.Getenv(qbtWebUIURLEnv)
	if baseURL == "" {
		return nil, fmt.Errorf("%s is not set", qbtWebUIURLEnv)
	}
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		return nil, err
	}
	client := qbittorrent.NewClient(baseURL)
	if err := client.Login(ctx, settings.Username, settings.Password); err != nil {
		return nil, err
	}
	return client, nil
}
