// Original Castrarium work -- not a port, though its observable status-promotion behavior
// (hasFile/monitored -> Available/Processing, per-season availability rolling up to the show)
// deliberately matches a bounded slice of Seerr's own RadarrScanner/SonarrScanner
// (server/lib/scanners/{radarr,sonarr}/index.ts and baseScanner.ts, read in full this session at
// seerr-team/seerr commit 66153957142510de2e3a79012322ae67f95c824a) for #299. The scoping note on
// #299 (posted before any of this was written, per AGENTS.md's task-breakdown rule) lists what
// upstream's own scanner does that this intentionally doesn't yet -- each a disclosed, tracked
// gap, not a silent drop:
//   - Orphan cleanup: resetting a Media/Season to Unknown and declining its Approved request
//     when the title disappears from every synced server. Status here only ever promotes
//     (Unknown/Pending/Processing/PartiallyAvailable -> something more available), never
//     demotes, and Blocklisted/Deleted rows are never touched at all.
//   - The 4K-tier "only clean up if every 4K server was scanned" gating, and the cross-server
//     deferred-reset bookkeeping upstream's resolveStatusResets does -- both moot until orphan
//     cleanup itself exists.
//   - Backfilling a brand-new Media row for Sonarr-only library content Castrarium has never
//     seen before: Sonarr's own series resource has no reliable TMDB id (only TVDB id), and
//     creating one would need a TMDB-by-TVDB-id lookup internal/metadata doesn't have yet. Movies
//     don't have this gap -- Radarr already reports tmdbId directly, so a new Media row can
//     always be created for Radarr-only content.
//   - Respecting an admin's EnableSpecialEpisodes setting: season 0 ("Specials") is always
//     excluded from a show's rollup here, matching the common case (most shows have none, or
//     have specials that never get files) -- EnableSpecialEpisodes=true including them in the
//     rollup too is a smaller, separate follow-up, not forgotten.
package mediasync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/mediaservers"
)

// Service runs the library sync for every configured Radarr/Sonarr server that has SyncEnabled
// on. See the package doc comment and the scoping note on #299 for exactly what it does and
// doesn't cover.
type Service struct {
	Servers *db.MediaServerRepository
	Media   *db.MediaRepository
	Logger  *slog.Logger
}

func radarrClientFor(server *db.RadarrServer) *mediaservers.RadarrClient {
	cfg := mediaservers.ServerConfig{Hostname: server.Hostname, Port: server.Port, UseSSL: server.UseSSL, APIKey: server.APIKey}
	if server.URLBase != nil {
		cfg.URLBase = *server.URLBase
	}
	return mediaservers.NewRadarrClient(cfg.BaseURL(), server.APIKey)
}

func sonarrClientFor(server *db.SonarrServer) *mediaservers.SonarrClient {
	cfg := mediaservers.ServerConfig{Hostname: server.Hostname, Port: server.Port, UseSSL: server.UseSSL, APIKey: server.APIKey}
	if server.URLBase != nil {
		cfg.URLBase = *server.URLBase
	}
	return mediaservers.NewSonarrClient(cfg.BaseURL(), server.APIKey)
}

// statusRank orders MediaStatus from least to most "available," for promote's own use.
// Blocklisted/Deleted are deliberately absent -- callers must check for and skip those
// themselves before calling promote, since this function has no way to refuse to downgrade them.
var statusRank = map[db.MediaStatus]int{
	db.MediaStatusUnknown:            0,
	db.MediaStatusPending:            1,
	db.MediaStatusProcessing:         2,
	db.MediaStatusPartiallyAvailable: 3,
	db.MediaStatusAvailable:          4,
}

// promote returns whichever of current/incoming is more available, per statusRank -- sync only
// ever promotes a status, never regresses one (see the package doc comment).
func promote(current, incoming db.MediaStatus) db.MediaStatus {
	if statusRank[incoming] > statusRank[current] {
		return incoming
	}
	return current
}

// isSticky reports whether status must never be changed by a sync run.
func isSticky(status db.MediaStatus) bool {
	return status == db.MediaStatusBlocklisted || status == db.MediaStatusDeleted
}

// SyncRadarr is the radarr-scan job's Run function (internal/jobs): for every configured Radarr
// server with SyncEnabled on, lists its library and promotes matching Media rows' availability.
// One server's failure is logged and does not stop the others; the first error seen (if any) is
// returned so the caller records it as this run's result.
func (s *Service) SyncRadarr(ctx context.Context) error {
	servers, err := s.Servers.ListRadarrServers(ctx)
	if err != nil {
		return fmt.Errorf("listing radarr servers: %w", err)
	}

	var firstErr error
	for _, server := range servers {
		if !server.SyncEnabled {
			continue
		}
		if err := s.syncRadarrServer(ctx, server); err != nil {
			s.Logger.Error("radarr sync failed for server", "server", server.Name, "error", err)
			if firstErr == nil {
				firstErr = fmt.Errorf("server %s: %w", server.Name, err)
			}
		}
	}
	return firstErr
}

func (s *Service) syncRadarrServer(ctx context.Context, server *db.RadarrServer) error {
	client := radarrClientFor(server)
	movies, err := client.GetAllMovies(ctx)
	if err != nil {
		return fmt.Errorf("listing movies: %w", err)
	}

	for _, movie := range movies {
		if err := s.syncMovie(ctx, server, movie); err != nil {
			s.Logger.Warn("radarr sync: failed to process movie", "server", server.Name, "tmdbId", movie.TMDBID, "error", err)
		}
	}
	return nil
}

// movieStatus maps a Radarr library entry to the status it implies, matching upstream's own
// addMovie/processMovie signal: a file on disk means Available; being monitored with no file yet
// means Processing; neither means there's nothing yet worth tracking.
func movieStatus(movie mediaservers.RadarrMovie) db.MediaStatus {
	switch {
	case movie.HasFile:
		return db.MediaStatusAvailable
	case movie.Monitored:
		return db.MediaStatusProcessing
	default:
		return db.MediaStatusUnknown
	}
}

func (s *Service) syncMovie(ctx context.Context, server *db.RadarrServer, movie mediaservers.RadarrMovie) error {
	computed := movieStatus(movie)
	if computed == db.MediaStatusUnknown {
		return nil
	}

	media, err := s.Media.GetMediaByTMDBID(ctx, movie.TMDBID, db.MediaTypeMovie)
	if errors.Is(err, db.ErrMediaNotFound) {
		status, status4k := db.MediaStatusUnknown, db.MediaStatusUnknown
		if server.Is4K {
			status4k = computed
		} else {
			status = computed
		}
		if _, err := s.Media.CreateMedia(ctx, db.MediaTypeMovie, movie.TMDBID, nil, status, status4k); err != nil {
			return fmt.Errorf("creating media: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("looking up media: %w", err)
	}

	current := media.Status
	if server.Is4K {
		current = media.Status4K
	}
	if isSticky(current) {
		return nil
	}
	promoted := promote(current, computed)
	if promoted == current {
		return nil
	}
	if _, err := s.Media.UpdateMediaStatusTrack(ctx, media.ID, server.Is4K, promoted); err != nil {
		return fmt.Errorf("updating media status: %w", err)
	}
	return nil
}

// SyncSonarr is the sonarr-scan job's Run function (internal/jobs) -- SyncRadarr's Sonarr twin.
func (s *Service) SyncSonarr(ctx context.Context) error {
	servers, err := s.Servers.ListSonarrServers(ctx)
	if err != nil {
		return fmt.Errorf("listing sonarr servers: %w", err)
	}

	var firstErr error
	for _, server := range servers {
		if !server.SyncEnabled {
			continue
		}
		if err := s.syncSonarrServer(ctx, server); err != nil {
			s.Logger.Error("sonarr sync failed for server", "server", server.Name, "error", err)
			if firstErr == nil {
				firstErr = fmt.Errorf("server %s: %w", server.Name, err)
			}
		}
	}
	return firstErr
}

func (s *Service) syncSonarrServer(ctx context.Context, server *db.SonarrServer) error {
	client := sonarrClientFor(server)
	series, err := client.GetAllSeries(ctx)
	if err != nil {
		return fmt.Errorf("listing series: %w", err)
	}

	for _, sr := range series {
		if err := s.syncSeries(ctx, server, sr); err != nil {
			s.Logger.Warn("sonarr sync: failed to process series", "server", server.Name, "tvdbId", sr.TVDBID, "error", err)
		}
	}
	return nil
}

// seasonStatus maps one Sonarr season's episode-file statistics (plus its own and its series'
// monitored flags) to the status it implies -- matching the observable outcome of upstream's own
// per-season availability check, without upstream's extra per-series TMDB lookup.
func seasonStatus(season mediaservers.SonarrSeason, seriesMonitored bool) db.MediaStatus {
	stats := season.Statistics
	switch {
	case stats.TotalEpisodeCount > 0 && stats.EpisodeFileCount >= stats.TotalEpisodeCount:
		return db.MediaStatusAvailable
	case stats.EpisodeFileCount > 0:
		return db.MediaStatusPartiallyAvailable
	case stats.TotalEpisodeCount > 0 && season.Monitored && seriesMonitored:
		return db.MediaStatusProcessing
	default:
		return db.MediaStatusUnknown
	}
}

// rollUpShowStatus derives a show's own status (for track is4k) from its tracked seasons --
// Available iff every non-special season with a file count is Available; PartiallyAvailable if
// any season is Available or PartiallyAvailable; Processing if any season is Processing; else
// Unknown. Season 0 ("Specials") is always excluded -- see the package doc comment.
func rollUpShowStatus(seasons []*db.Season, is4k bool) db.MediaStatus {
	allAvailable := true
	anyAvailableOrPartial := false
	anyProcessing := false
	counted := false

	for _, season := range seasons {
		if season.SeasonNumber == 0 {
			continue
		}
		track := season.Status
		if is4k {
			track = season.Status4K
		}
		switch track {
		case db.MediaStatusAvailable:
			counted = true
			anyAvailableOrPartial = true
		case db.MediaStatusPartiallyAvailable:
			counted = true
			anyAvailableOrPartial = true
			allAvailable = false
		case db.MediaStatusProcessing:
			counted = true
			anyProcessing = true
			allAvailable = false
		default:
			allAvailable = false
		}
	}

	switch {
	case counted && allAvailable:
		return db.MediaStatusAvailable
	case anyAvailableOrPartial:
		return db.MediaStatusPartiallyAvailable
	case anyProcessing:
		return db.MediaStatusProcessing
	default:
		return db.MediaStatusUnknown
	}
}

func (s *Service) syncSeries(ctx context.Context, server *db.SonarrServer, series mediaservers.SonarrSeries) error {
	media, err := s.Media.GetMediaByTVDBID(ctx, series.TVDBID)
	if errors.Is(err, db.ErrMediaNotFound) {
		// Disclosed gap (package doc comment): a Sonarr-only series Castrarium has never seen
		// before can't be backfilled without a TMDB-by-TVDB-id lookup this slice doesn't make.
		return nil
	}
	if err != nil {
		return fmt.Errorf("looking up media: %w", err)
	}

	showTrack := media.Status
	if server.Is4K {
		showTrack = media.Status4K
	}
	if isSticky(showTrack) {
		return nil
	}

	existingSeasons, err := s.Media.GetSeasonsByMediaID(ctx, media.ID)
	if err != nil {
		return fmt.Errorf("listing seasons: %w", err)
	}
	seasonByNumber := make(map[int]*db.Season, len(existingSeasons))
	for _, es := range existingSeasons {
		seasonByNumber[es.SeasonNumber] = es
	}

	for _, sn := range series.Seasons {
		if sn.SeasonNumber == 0 {
			continue
		}
		computed := seasonStatus(sn, series.Monitored)
		if computed == db.MediaStatusUnknown {
			continue
		}

		existing, ok := seasonByNumber[sn.SeasonNumber]
		if !ok {
			status, status4k := db.MediaStatusUnknown, db.MediaStatusUnknown
			if server.Is4K {
				status4k = computed
			} else {
				status = computed
			}
			created, err := s.Media.CreateSeason(ctx, media.ID, sn.SeasonNumber, status, status4k)
			if err != nil {
				return fmt.Errorf("creating season %d: %w", sn.SeasonNumber, err)
			}
			seasonByNumber[sn.SeasonNumber] = created
			continue
		}

		seasonTrack := existing.Status
		if server.Is4K {
			seasonTrack = existing.Status4K
		}
		if isSticky(seasonTrack) {
			continue
		}
		promoted := promote(seasonTrack, computed)
		if promoted == seasonTrack {
			continue
		}
		newStatus, new4k := existing.Status, existing.Status4K
		if server.Is4K {
			new4k = promoted
		} else {
			newStatus = promoted
		}
		updated, err := s.Media.UpdateSeasonStatus(ctx, existing.ID, newStatus, new4k)
		if err != nil {
			return fmt.Errorf("updating season %d: %w", sn.SeasonNumber, err)
		}
		seasonByNumber[sn.SeasonNumber] = updated
	}

	seasons := make([]*db.Season, 0, len(seasonByNumber))
	for _, se := range seasonByNumber {
		seasons = append(seasons, se)
	}
	rolled := rollUpShowStatus(seasons, server.Is4K)
	if rolled == db.MediaStatusUnknown {
		return nil
	}
	promotedShow := promote(showTrack, rolled)
	if promotedShow == showTrack {
		return nil
	}
	if _, err := s.Media.UpdateMediaStatusTrack(ctx, media.ID, server.Is4K, promotedShow); err != nil {
		return fmt.Errorf("updating show status: %w", err)
	}
	return nil
}
