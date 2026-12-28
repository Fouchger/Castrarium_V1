package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"time"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/cardigann"
	"github.com/Fouchger/Castrarium/internal/connect"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/dockerctl"
	"github.com/Fouchger/Castrarium/internal/downloaders"
	"github.com/Fouchger/Castrarium/internal/indexerproxy"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/qbittorrent"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrMovieNotFound, ErrEpisodeNotFound, ErrQbittorrentUnreachable,
// ErrDuplicateGrab and ErrVPNTunnelDown let GrabMovieRelease/
// GrabEpisodeRelease's callers (the HTTP handlers below, and
// internal/autosearch for #246/#252's automatic grab) distinguish a bad
// movie/episode id, a qbittorrent-side failure, an already-in-flight grab
// or a down VPN tunnel from each other without parsing error strings.
var (
	ErrMovieNotFound          = errors.New("movie not found in the library")
	ErrEpisodeNotFound        = errors.New("episode not found")
	ErrQbittorrentUnreachable = errors.New("unable to reach qbittorrent")
	ErrDuplicateGrab          = errors.New("already grabbed and still downloading")
	ErrVPNTunnelDown          = errors.New("VPN tunnel is down")
)

// gluetunHealthy decides, from a container status alone, whether Gluetun's
// own healthcheck -- real VPN connectivity, not just that the container
// exists or is running (see docker-compose.yml's own comment on gluetun's
// HEALTHCHECK) -- currently reports healthy. Split out from
// vpnTunnelHealthy below so this decision is unit-testable without a real
// Docker daemon. A container with no recorded health at all (Health == "",
// e.g. gluetun still joining its network) is treated the same as
// unhealthy: there's nothing here to confirm the tunnel is actually up.
func gluetunHealthy(status dockerctl.Status) bool {
	return status.Running && status.Health == "healthy"
}

// vpnTunnelHealthy reports whether Gluetun's VPN tunnel is confirmed up
// before a release is sent to qbittorrent (see issue #275): checked via
// the same Docker API internal/dockerctl already talks to over
// socket-proxy, rather than querying Gluetun's own control server, so this
// needs no extra port, auth or env var beyond what Settings > Downloaders
// already configures. Any uncertainty -- the inspect call itself failing,
// not just an explicit "unhealthy" -- is treated conservatively as "not
// confirmed up", since the point is to never silently send a release
// outside the tunnel.
var vpnTunnelHealthy = func(ctx context.Context) bool {
	status, err := dockerctl.GetStatus(ctx, dockerctl.Gluetun)
	if err != nil {
		return false
	}
	return gluetunHealthy(status)
}

// radarrDownloadCategory/radarrCompleteCategory and
// sonarrDownloadCategory/sonarrCompleteCategory match the categories
// already pre-configured in internal/qbittorrent/categories.go
// (DefaultCategories), so a grabbed release lands in the right save path
// without any extra category setup.
const (
	radarrDownloadCategory = "radarr-download"
	radarrCompleteCategory = "radarr-complete"
	sonarrDownloadCategory = "sonarr-download"
	sonarrCompleteCategory = "sonarr-complete"
)

// qbittorrentClient logs into qbittorrent's WebUI using this app's own
// stored settings, ready for AddTorrent/ListTorrents/SetTorrentCategory.
var qbittorrentClient = func(ctx context.Context) (*qbittorrent.Client, error) {
	settings, err := downloaders.GetQbittorrentSettings()
	if err != nil {
		return nil, err
	}
	client := qbittorrent.NewClient(qbittorrentBaseURL(settings.WebUIPort))
	if err := client.Login(ctx, settings.Username, settings.Password); err != nil {
		return nil, err
	}
	return client, nil
}

// sendReleaseToQbittorrent is the shared tail end of GrabMovieRelease,
// GrabEpisodeRelease and addToDownloadClient: hand a release to qbittorrent
// under category. qbittorrent fetches downloadURL itself and has no
// session of its own, so a release from a login-gated Cardigann indexer
// (looked up here by indexerName, all a grab carries through) would 401/
// redirect-to-login there (#384) -- this signs in and fetches the file
// over Castrarium's own session instead, then hands qbittorrent the raw
// bytes. Any other indexer, or one no longer found by that name, keeps the
// original behavior of handing qbittorrent the URL to fetch itself.
func sendReleaseToQbittorrent(ctx context.Context, pool *pgxpool.Pool, client *qbittorrent.Client, downloadURL, indexerName, category string) error {
	ix, err := db.GetIndexerByName(ctx, pool, indexerName)
	if err != nil {
		return client.AddTorrent(ctx, downloadURL, category)
	}
	return sendReleaseToQbittorrentForIndexer(ctx, pool, client, ix, downloadURL, category)
}

// sendReleaseToQbittorrentForIndexer is sendReleaseToQbittorrent's
// counterpart for a caller that already has the full Indexer row (e.g.
// handleGrabIndexerRelease, which looked it up by id, not name) -- same
// Cardigann-login check, without a redundant DB lookup.
func sendReleaseToQbittorrentForIndexer(ctx context.Context, pool *pgxpool.Pool, client *qbittorrent.Client, ix db.Indexer, downloadURL, category string) error {
	limits := qbittorrent.SeedLimits{Ratio: ix.SeedRatio, Time: ix.SeedTime}
	if ix.Implementation != models.IndexerImplementationCardigann {
		return client.AddTorrentWithSeedLimits(ctx, downloadURL, category, limits)
	}
	settings := cardigannSettingsOf(ix)
	def, err := cardigann.LoadByID(settings.CatalogID)
	if err != nil {
		return client.AddTorrentWithSeedLimits(ctx, downloadURL, category, limits)
	}
	proxy, err := resolveIndexerProxy(ctx, pool, ix)
	if err != nil {
		return err
	}
	if def.Download != nil {
		resolved, err := resolveTwoStepDownload(ctx, def, settings.Config, downloadURL, proxy)
		if err != nil {
			return fmt.Errorf("resolving %s's download link: %w", def.Name, err)
		}
		if def.Login == nil {
			// qbittorrent fetches resolved itself -- a magnet URI or a
			// direct, unauthenticated .torrent URL, same as the no-login,
			// no-two-step case just below.
			return client.AddTorrentWithSeedLimits(ctx, resolved, category, limits)
		}
		downloadURL = resolved
	}
	if def.Login == nil {
		return client.AddTorrentWithSeedLimits(ctx, downloadURL, category, limits)
	}
	data, err := cardigann.FetchAuthenticated(ctx, def, settings.Config, downloadURL, proxy)
	if err != nil {
		return fmt.Errorf("fetching release over %s's session: %w", def.Name, err)
	}
	return client.AddTorrentFileWithSeedLimits(ctx, filenameFromURL(downloadURL), data, category, limits)
}

// resolveTwoStepDownload fetches detailsURL (downloadURL falls back to
// the row's own details link whenever def.Download is set, since the
// search page never carries a direct one for these sites -- #433) and
// extracts the real download link from it via def.Download's selectors.
// A login-gated indexer fetches that details page over its own
// authenticated session, same as any other authenticated fetch; a public
// one uses a plain client. proxy (#211/#349) is the indexer's own
// configured proxy, if any -- 1337x's own details page sits behind the
// same IP-reputation block its search results do.
func resolveTwoStepDownload(ctx context.Context, def *cardigann.Definition, config map[string]string, detailsURL string, proxy *indexerproxy.Config) (string, error) {
	var body []byte
	var err error
	if def.Login != nil {
		body, err = cardigann.FetchAuthenticated(ctx, def, config, detailsURL, proxy)
	} else {
		body, err = cardigann.FetchDownloadPage(ctx, def, detailsURL, proxy)
	}
	if err != nil {
		return "", err
	}
	return cardigann.ResolveDownload(def, string(body))
}

// filenameFromURL is the filename sendReleaseToQbittorrent gives
// AddTorrentFile's multipart part -- qbittorrent doesn't act on it beyond
// that, so a plausible name/extension from the URL's own path is enough,
// falling back to a generic one when there's nothing usable there.
func filenameFromURL(downloadURL string) string {
	if parsed, err := url.Parse(downloadURL); err == nil {
		if base := path.Base(parsed.Path); base != "" && base != "." && base != "/" {
			return base
		}
	}
	return "release.torrent"
}

type grabBody struct {
	DownloadURL string `json:"downloadUrl"`
	Title       string `json:"title"`
	IndexerName string `json:"indexerName"`
}

// handleGrabMovieRelease implements POST /api/v1/movies/{id}/grab: sends a
// release (one Wanted > Missing search result) to qbittorrent, the Go
// equivalent of Radarr's own Grab action, and records the event in History.
func (s *Server) handleGrabMovieRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body grabBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DownloadURL == "" || body.Title == "" {
		writeError(w, http.StatusBadRequest, "downloadUrl and title are required.")
		return
	}

	err = GrabMovieRelease(r.Context(), s.DB, id, pastedGrab(body))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrMovieNotFound):
		writeError(w, http.StatusNotFound, "Movie not found in the library.")
	case errors.Is(err, ErrDuplicateGrab):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrVPNTunnelDown):
		writeError(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, ErrQbittorrentUnreachable):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "Grabbed, but failed to record history.")
	}
}

// GrabMovieRelease sends a release to qbittorrent and records the event in
// History — the actual grab, shared by handleGrabMovieRelease above (a
// user-picked release from the Wanted page's interactive search) and
// internal/autosearch (#246's automatic search, via a GrabFunc so this
// package doesn't import that one — see autosearch's own doc comment).
// Before sending anything to qbittorrent, it confirms Gluetun's VPN
// tunnel is actually up (see issue #275), not just that the qbittorrent
// container is running, then checks for an already in-flight grab of this
// movie (see issue #262): if the movie's latest history event is "grabbed"
// and that release is still present in qbittorrent's radarr-download
// queue, it returns ErrDuplicateGrab rather than starting a second,
// redundant download — whether the duplicate was triggered twice by hand,
// or raced against the automatic autosearch job. A movie whose latest
// event is "imported" is never treated as a
// duplicate here, so a deliberate re-grab (a future quality upgrade, see
// #263) is unaffected.
// qbittorrent's own add API doesn't echo back the new torrent's hash, so
// this does a short best-effort lookup by name afterward to tag the history
// row with it — the download-completion job (see
// internal/httpapi/download_monitor.go) needs that hash to know when this
// specific release finishes. A grab still counts as successful even if that
// lookup comes up empty; the title just won't auto-import later.
func GrabMovieRelease(ctx context.Context, pool *pgxpool.Pool, movieID int, grab models.ReleaseGrab) error {
	downloadURL, title, indexerName := grab.DownloadURL, grab.Title, grab.IndexerName
	movie, err := db.GetMovieLibraryEntry(ctx, pool, movieID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrMovieNotFound, err)
	}

	if !vpnTunnelHealthy(ctx) {
		return ErrVPNTunnelDown
	}

	client, err := qbittorrentClient(ctx)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrQbittorrentUnreachable, err)
	}

	var superseded models.DownloadHistoryEntry
	if latest, err := db.FindLatestGrab(ctx, pool, movieID); err == nil && latest.EventType == models.DownloadEventGrabbed {
		torrents, listErr := client.ListTorrents(ctx, radarrDownloadCategory)
		if listErr != nil || torrentStillActive(torrents, latest.TorrentHash, latest.SourceTitle) {
			unknown := movie.HasFile && !models.QualityKnown(movie.FileQuality)
			if listErr != nil || !unknown || !refusedDownload(torrents, latest, grab.Data.ReleaseSource) {
				return fmt.Errorf("%w: %q", ErrDuplicateGrab, latest.SourceTitle)
			}
			superseded = latest
		}
	}

	if err := sendReleaseToQbittorrent(ctx, pool, client, downloadURL, indexerName, radarrDownloadCategory); err != nil {
		return fmt.Errorf("%w: unable to send this release to qbittorrent: %v", ErrQbittorrentUnreachable, err)
	}

	hash := grab.InfoHash
	if hash == "" {
		hash = findTorrentHashByName(ctx, client, title, radarrDownloadCategory)
	}
	quality := grab.Quality
	if quality == "" {
		quality = models.ParseQuality(title)
	}
	data := grab.Data
	data.DownloadClient = "qBittorrent"
	publishMovieGrab(ctx, pool, movie, connect.Release{
		Title: title, Quality: quality, Indexer: indexerName, ReleaseGroup: data.ReleaseGroup, Size: data.Size,
	}, hash)
	if err := db.AddMovieHistory(ctx, pool, movieID, models.DownloadEventGrabbed, title, quality, hash, indexerName, data); err != nil {
		return fmt.Errorf("grabbed, but failed to record history: %w", err)
	}
	setAside(ctx, client, superseded, hash, title, radarrCompleteCategory)
	return nil
}

// pastedGrab is the grab of a release the user picked from a plain search,
// which says nothing about it but its name.
func pastedGrab(body grabBody) models.ReleaseGrab {
	data := models.HistoryData{
		ReleaseSource: models.ReleaseSourceInteractiveSearch,
		ReleaseGroup:  models.ParseReleaseGroup(body.Title),
	}
	data.Proper, data.Real = models.ParseRevision(body.Title)
	return models.ReleaseGrab{DownloadURL: body.DownloadURL, Title: body.Title, IndexerName: body.IndexerName, Data: data}
}

// GrabEpisodeRelease is GrabMovieRelease's episode-level counterpart (see
// issue #252): same qbittorrent add + best-effort hash lookup + History
// row, just against the sonarr-download category and
// AddEpisodeDownloadHistory. A season-pack release (one file covering a
// whole season) is grabbed the same way as a single-episode one -- this
// phase doesn't extract or re-match individual files out of a multi-file
// torrent, so CheckCompletedEpisodeDownloads will mark only the episode
// this release was grabbed for as imported, same as a single-episode grab.
func GrabEpisodeRelease(ctx context.Context, pool *pgxpool.Pool, episodeID int, downloadURL, title, indexerName string) error {
	return grabEpisode(ctx, pool, episodeID, downloadURL, title, indexerName, models.ReleaseSourceSearch)
}

// grabEpisode is GrabEpisodeRelease, recording who chose the release.
func grabEpisode(ctx context.Context, pool *pgxpool.Pool, episodeID int, downloadURL, title, indexerName, source string) error {
	episode, err := db.GetEpisodeByID(ctx, pool, episodeID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrEpisodeNotFound, err)
	}

	if !vpnTunnelHealthy(ctx) {
		return ErrVPNTunnelDown
	}

	client, err := qbittorrentClient(ctx)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrQbittorrentUnreachable, err)
	}

	var superseded models.DownloadHistoryEntry
	if latest, err := db.FindLatestEpisodeGrab(ctx, pool, episodeID); err == nil && latest.EventType == models.DownloadEventGrabbed {
		torrents, listErr := client.ListTorrents(ctx, sonarrDownloadCategory)
		if listErr != nil || torrentStillActive(torrents, latest.TorrentHash, latest.SourceTitle) {
			unknown := episode.HasFile && !models.QualityKnown(episode.FileQuality)
			if listErr != nil || !unknown || !refusedDownload(torrents, latest, source) {
				return fmt.Errorf("%w: %q", ErrDuplicateGrab, latest.SourceTitle)
			}
			superseded = latest
		}
	}

	if err := sendReleaseToQbittorrent(ctx, pool, client, downloadURL, indexerName, sonarrDownloadCategory); err != nil {
		return fmt.Errorf("%w: unable to send this release to qbittorrent: %v", ErrQbittorrentUnreachable, err)
	}

	hash := findTorrentHashByName(ctx, client, title, sonarrDownloadCategory)
	quality := models.ParseQuality(title)
	publishEpisodeGrab(ctx, pool, episode, connect.Release{
		Title: title, Quality: quality, Indexer: indexerName, ReleaseGroup: models.ParseReleaseGroup(title),
	}, hash)
	if err := db.AddEpisodeDownloadHistory(ctx, pool, episodeID, models.DownloadEventGrabbed, title, quality, hash, indexerName, models.HistoryData{ReleaseSource: source}); err != nil {
		return fmt.Errorf("grabbed, but failed to record history: %w", err)
	}
	setAside(ctx, client, superseded, hash, title, sonarrCompleteCategory)
	return nil
}

// torrentStillActive reports whether torrents (the live radarr-download or
// sonarr-download queue) still contains the release a history row's
// "grabbed" event recorded -- matched by hash, falling back to the exact
// source title when hash is empty (the existing, accepted limitation of
// findTorrentHashByName's own best-effort lookup). A release absent from
// both is one qbittorrent finished and recategorized, or one removed
// outside the app -- either way, not a duplicate to guard against.
func torrentStillActive(torrents []qbittorrent.Torrent, hash, title string) bool {
	for _, t := range torrents {
		if (hash != "" && t.Hash == hash) || t.Name == title {
			return true
		}
	}
	return false
}

// hashLookupAttempts/hashLookupInterval bound findTorrentHashByName's
// retry loop: a single 1s-delayed attempt (the pre-#289 behavior) missed
// often enough on a torrent qbittorrent hadn't finished registering yet
// that the grab's history row kept an empty hash forever -- download
// completion (see download_monitor.go) matches on that hash, so a miss
// here meant the torrent could finish downloading and never auto-import,
// only to be re-grabbed by the next hourly auto-search pass since the
// movie/episode still looked "missing".
const (
	hashLookupAttempts = 5
	hashLookupInterval = 1 * time.Second
)

// findTorrentHashByName gives qbittorrent a moment to register a
// just-added torrent, then looks it up by exact name match within
// category, retrying a few times (see hashLookupAttempts, #289) since one
// attempt right after AddTorrent often runs before qbittorrent has
// finished registering it. Returns "" if it still can't be found — the
// caller treats that as non-fatal.
func findTorrentHashByName(ctx context.Context, client *qbittorrent.Client, title, category string) string {
	for i := 0; i < hashLookupAttempts; i++ {
		time.Sleep(hashLookupInterval)
		torrents, err := client.ListTorrents(ctx, category)
		if err != nil {
			continue
		}
		for _, t := range torrents {
			if t.Name == title {
				return t.Hash
			}
		}
	}
	return ""
}

// handleGrabEpisodeRelease implements POST /api/v1/series/episodes/{id}/grab:
// the episode-level counterpart to handleGrabMovieRelease (see issue #252).
func (s *Server) handleGrabEpisodeRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id.")
		return
	}
	var body grabBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DownloadURL == "" || body.Title == "" {
		writeError(w, http.StatusBadRequest, "downloadUrl and title are required.")
		return
	}

	err = grabEpisode(r.Context(), s.DB, id, body.DownloadURL, body.Title, body.IndexerName, models.ReleaseSourceInteractiveSearch)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrEpisodeNotFound):
		writeError(w, http.StatusNotFound, "Episode not found.")
	case errors.Is(err, ErrDuplicateGrab):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrVPNTunnelDown):
		writeError(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, ErrQbittorrentUnreachable):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "Grabbed, but failed to record history.")
	}
}

// handleListQueue implements GET /api/v1/queue: reads live in-progress
// radarr-download and sonarr-download torrents straight from qbittorrent,
// mirroring Radarr's and Sonarr's own Activity > Queue merged onto one
// shared view (it has no DB-tracked queue of its own — qbittorrent is the
// source of truth).
func (s *Server) handleListQueue(w http.ResponseWriter, r *http.Request) {
	client, err := qbittorrentClient(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, []qbittorrent.Torrent{})
		return
	}
	downloading, err := client.ListTorrents(r.Context(), radarrDownloadCategory)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to read the download queue.")
		return
	}
	episodesDownloading, err := client.ListTorrents(r.Context(), sonarrDownloadCategory)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Unable to read the download queue.")
		return
	}
	downloading = append(downloading, episodesDownloading...)
	if downloading == nil {
		downloading = []qbittorrent.Torrent{}
	}
	writeJSON(w, http.StatusOK, downloading)
}

// handleListDownloadHistory implements GET /api/v1/history.
func (s *Server) handleListDownloadHistory(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("take"))
	entries, err := db.ListDownloadHistory(r.Context(), s.DB, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Unable to retrieve history.")
		return
	}
	if entries == nil {
		entries = []models.DownloadHistoryEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// refusedDownload reports whether latest is a finished download which the
// automatic import refused, and a release picked by hand may take the place of
// (#635). The caller knows the library file is of unknown quality.
func refusedDownload(torrents []qbittorrent.Torrent, latest models.DownloadHistoryEntry, source string) bool {
	if source != models.ReleaseSourceInteractiveSearch || pickedByHand(latest) {
		return false
	}
	return slices.ContainsFunc(torrents, func(t qbittorrent.Torrent) bool {
		return t.Hash == latest.TorrentHash && t.Progress >= 1 && completedTorrentStates[t.State]
	})
}

// setAside takes a superseded download out of the import queue, so that it is
// not later imported over its replacement. The torrent and its data are kept.
func setAside(ctx context.Context, client *qbittorrent.Client, superseded models.DownloadHistoryEntry, hash, title, category string) {
	// Picking the same release again imports the torrent already there.
	if superseded.TorrentHash == "" || superseded.TorrentHash == hash || superseded.SourceTitle == title {
		return
	}
	if err := client.SetTorrentCategory(ctx, superseded.TorrentHash, category); err != nil {
		applog.Warnf("Downloads", "recategorizing the superseded torrent %s: %v", superseded.TorrentHash, err)
	}
}
