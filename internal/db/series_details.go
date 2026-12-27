package db

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListSeriesEpisodes returns a series' episodes for its page, each with
// whether a release for it is waiting to be imported.
func ListSeriesEpisodes(ctx context.Context, pool *pgxpool.Pool, seriesID int) ([]models.SeriesEpisode, error) {
	rows, err := pool.Query(ctx, `
		SELECT e.id, s.season_number, e.episode_number, e.title, e.overview,
		       COALESCE(to_char(e.air_date, 'YYYY-MM-DD'), ''), e.monitored, e.has_file,
		       COALESCE(e.file_quality, ''), e.file_size, e.file_path,
		       COALESCE((SELECT dh.event_type = 'grabbed' FROM download_history dh
		                 WHERE dh.episode_id = e.id ORDER BY dh.created_at DESC LIMIT 1), false)
		FROM episode e JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1
		ORDER BY s.season_number, e.episode_number`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.SeriesEpisode{}
	for rows.Next() {
		var e models.SeriesEpisode
		if err := rows.Scan(&e.ID, &e.SeasonNumber, &e.EpisodeNumber, &e.Title, &e.Overview,
			&e.AirDate, &e.Monitored, &e.HasFile, &e.Quality, &e.Size, &e.Path, &e.Grabbed); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetSeasonMonitored monitors or unmonitors a season and all its episodes, as
// Sonarr's season bookmark does.
func SetSeasonMonitored(ctx context.Context, pool *pgxpool.Pool, seriesID, seasonNumber int, monitored bool) error {
	var seasonID int
	if err := pool.QueryRow(ctx, `
		UPDATE season SET monitored = $3 WHERE series_id = $1 AND season_number = $2 RETURNING id`,
		seriesID, seasonNumber, monitored).Scan(&seasonID); err != nil {
		return err
	}
	_, err := pool.Exec(ctx, `UPDATE episode SET monitored = $2 WHERE season_id = $1`, seasonID, monitored)
	return err
}

// SetEpisodesMonitored monitors or unmonitors the given episodes.
func SetEpisodesMonitored(ctx context.Context, pool *pgxpool.Pool, ids []int, monitored bool) error {
	_, err := pool.Exec(ctx, `UPDATE episode SET monitored = $2 WHERE id = ANY($1)`, ids, monitored)
	return err
}

// ListSeriesHistory returns a series' history, newest first, narrowed to a
// season or an episode when those are not nil or 0.
func ListSeriesHistory(ctx context.Context, pool *pgxpool.Pool, seriesID int, season *int, episodeID int) ([]models.DownloadHistoryEntry, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+`
		WHERE sl.id = $1 AND ($2::int IS NULL OR se.season_number = $2) AND ($3 = 0 OR e.id = $3)
		ORDER BY dh.created_at DESC`, seriesID, season, episodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.DownloadHistoryEntry{}
	for rows.Next() {
		entry, err := scanDownloadHistoryEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}
