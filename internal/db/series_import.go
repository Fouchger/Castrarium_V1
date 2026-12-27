// Monitor choices ported from Sonarr (GPL-3.0); see
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.

package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SetSeriesImportOptions records the folder a series was imported from and
// what Library Import chose for it.
func SetSeriesImportOptions(ctx context.Context, pool *pgxpool.Pool, id int, folderPath, seriesType string, seasonFolder bool, language string, monitored bool) error {
	_, err := pool.Exec(ctx, `
		UPDATE series_library
		SET folder_path = $1, series_type = $2, season_folder = $3, metadata_language = $4, monitored = $5
		WHERE id = $6`, folderPath, seriesType, seasonFolder, language, monitored, id)
	return err
}

// episodeMonitorPredicates is Sonarr's EpisodeRepository.SetMonitored: which
// episodes each Monitor choice covers. Specials are never covered. $1 is the
// series; the season bounds are subqueries so every mode takes one argument.
var episodeMonitorPredicates = map[string]string{
	"all":      `true`,
	"future":   `(e.air_date IS NULL OR e.air_date >= CURRENT_DATE)`,
	"missing":  `NOT e.has_file`,
	"existing": `e.has_file`,
	"recent":   `(e.air_date IS NULL OR e.air_date >= CURRENT_DATE - 90)`,
	"pilot": `s.season_number = (SELECT min(season_number) FROM season WHERE series_id = $1 AND season_number > 0)
		AND e.episode_number = 1`,
	"firstSeason": `s.season_number = (SELECT min(season_number) FROM season WHERE series_id = $1 AND season_number > 0)`,
	"lastSeason":  `s.season_number = (SELECT max(season_number) FROM season WHERE series_id = $1)`,
	"none":        `false`,
}

// ValidEpisodeMonitor reports whether mode is a Monitor choice.
func ValidEpisodeMonitor(mode string) bool {
	_, ok := episodeMonitorPredicates[mode]
	return ok
}

// ApplyEpisodeMonitor sets which of a series' episodes and seasons are
// monitored, as Sonarr's EpisodeMonitoredService does when a series is added.
func ApplyEpisodeMonitor(ctx context.Context, pool *pgxpool.Pool, seriesID int, mode string) error {
	predicate, ok := episodeMonitorPredicates[mode]
	if !ok {
		return nil
	}
	if _, err := pool.Exec(ctx, `
		UPDATE episode e SET monitored = (s.season_number > 0 AND `+predicate+`)
		FROM season s WHERE e.season_id = s.id AND s.series_id = $1`, seriesID); err != nil {
		return err
	}
	// A season is monitored when any of its episodes is, except that a
	// pilot leaves its season unmonitored.
	_, err := pool.Exec(ctx, `
		UPDATE season s SET monitored = $2::text <> 'pilot' AND EXISTS (
			SELECT 1 FROM episode e WHERE e.season_id = s.id AND e.monitored
		) WHERE s.series_id = $1`, seriesID, mode)
	return err
}

// ClearEpisodeFile records that an episode's file is no longer on disk.
func ClearEpisodeFile(ctx context.Context, pool *pgxpool.Pool, episodeID int) error {
	_, err := pool.Exec(ctx, `UPDATE episode SET has_file = false, file_quality = NULL, file_size = 0, file_path = '' WHERE id = $1`, episodeID)
	return err
}

// FindEpisodeIDsByAirDate returns a daily series' episodes aired on date
// (YYYY-MM-DD).
func FindEpisodeIDsByAirDate(ctx context.Context, pool *pgxpool.Pool, seriesID int, date string) ([]int, error) {
	rows, err := pool.Query(ctx, `
		SELECT e.id FROM episode e JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1 AND e.air_date = $2::date`, seriesID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
