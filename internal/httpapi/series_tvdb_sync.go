package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/tmdb"
	"github.com/Fouchger/Castrarium/internal/tvdb"
)

// tvdbEpisodes and tvDetails are changed by tests.
var (
	tvdbEpisodes = tvdb.GetEpisodes
	tvDetails    = tmdb.GetTvDetails
)

// syncTVDBEpisodes brings the episodes of a TVDB numbered series up to date (#629). Rows are matched by season and
// episode number, as in Sonarr's RefreshEpisodeService, and rows TVDB no longer lists are removed (see
// db.PruneEpisodes). When TVDB cannot be read
// nothing changes: another source's numbers would overwrite these.
func syncTVDBEpisodes(ctx context.Context, pool *pgxpool.Pool, seriesID, tvdbID int) {
	episodes, err := tvdbEpisodes(tvdbID)
	if err != nil {
		applog.Warnf("Series", "syncTVDBEpisodes: episodes of series %d: %v", seriesID, err)
		return
	}
	seasons := map[int]int{}  // number to id
	seen := map[[2]int]bool{} // TVDB can list a number twice; the first counts
	for _, e := range episodes {
		if seen[[2]int{e.SeasonNumber, e.EpisodeNumber}] {
			continue
		}
		seen[[2]int{e.SeasonNumber, e.EpisodeNumber}] = true
		seasonID, ok := seasons[e.SeasonNumber]
		if !ok {
			if seasonID, err = db.AddSeason(ctx, pool, seriesID, e.SeasonNumber); err != nil {
				applog.Warnf("Series", "syncTVDBEpisodes: add season %d for series %d: %v", e.SeasonNumber, seriesID, err)
				continue
			}
			seasons[e.SeasonNumber] = seasonID
		}
		title := e.Name
		if title == "" {
			title = "TBA"
		}
		err = db.AddEpisode(ctx, pool, seasonID, e.EpisodeNumber, title, e.AirDate, e.Overview, 0)
		if err == nil {
			err = db.SetEpisodeTVDB(ctx, pool, seasonID, e.EpisodeNumber, e.ID, e.AbsoluteNumber)
		}
		if err != nil {
			applog.Warnf("Series", "syncTVDBEpisodes: add episode S%02dE%02d for series %d: %v", e.SeasonNumber, e.EpisodeNumber, seriesID, err)
		}
	}
	var numbers []int
	listed := map[int][]int{}
	for key := range seen {
		if listed[key[0]] == nil {
			numbers = append(numbers, key[0])
		}
		listed[key[0]] = append(listed[key[0]], key[1])
	}
	if err := db.PruneEpisodes(ctx, pool, seriesID, numbers, listed); err != nil {
		applog.Warnf("Series", "syncTVDBEpisodes: removing episodes of series %d: %v", seriesID, err)
	}
}
