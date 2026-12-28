package db

import (
	"context"
	"encoding/json"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AddSeason inserts a season row if it doesn't already exist, returning its
// id. A new regular season is monitored like the latest one before it;
// specials start unmonitored.
// Called by the TMDB sync in internal/httpapi (see
// series_handlers.go's syncSeriesEpisodes) -- this package stays
// TMDB-agnostic, same separation movie_library.go keeps from internal/tmdb.
func AddSeason(ctx context.Context, pool *pgxpool.Pool, seriesID, seasonNumber int) (int, error) {
	var id int
	err := pool.QueryRow(ctx, `
		INSERT INTO season (series_id, season_number, monitored)
		VALUES ($1, $2::int, $2::int > 0 AND COALESCE((SELECT monitor_new_items = 'all' FROM series_library WHERE id = $1), true) AND COALESCE((
			SELECT monitored FROM season
			WHERE series_id = $1 AND season_number > 0
			ORDER BY season_number DESC LIMIT 1
		), true))
		ON CONFLICT (series_id, season_number) DO UPDATE SET season_number = EXCLUDED.season_number
		RETURNING id
	`, seriesID, seasonNumber).Scan(&id)
	return id, err
}

// AddEpisode inserts an episode row if it doesn't already exist (matched by
// season + episode number), updating its title/air date if it does --
// re-syncing a series (e.g. re-adding after removal) shouldn't duplicate
// or orphan existing has_file/monitored state.
func AddEpisode(ctx context.Context, pool *pgxpool.Pool, seasonID, episodeNumber int, title, airDate, overview string, runtime int) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO episode (season_id, episode_number, title, air_date, monitored, overview, runtime)
		SELECT id, $2, $3, NULLIF($4, '')::date, monitored, $5, $6 FROM season WHERE id = $1
		ON CONFLICT (season_id, episode_number) DO UPDATE SET
			title = EXCLUDED.title, air_date = EXCLUDED.air_date, overview = EXCLUDED.overview,
			runtime = CASE WHEN EXCLUDED.runtime > 0 THEN EXCLUDED.runtime ELSE episode.runtime END
	`, seasonID, episodeNumber, title, airDate, overview, runtime)
	return err
}

const episodeColumns = `
	e.id, s.season_number, e.episode_number, e.title, to_char(e.air_date, 'YYYY-MM-DD'),
	e.monitored, e.has_file, e.file_quality, sl.id, sl.title, qp.cutoff,
	qp.upgrade_allowed, qp.items, e.runtime, sl.runtime
`

const episodeFrom = `
	FROM episode e
	JOIN season s ON s.id = e.season_id
	JOIN series_library sl ON sl.id = s.series_id
	JOIN quality_profile qp ON qp.id = sl.quality_profile_id
`

func scanEpisode(row pgx.Row) (models.Episode, error) {
	var e models.Episode
	var airDate *string
	var fileQuality *string
	var items []byte
	if err := row.Scan(
		&e.ID, &e.SeasonNumber, &e.EpisodeNumber, &e.Title, &airDate,
		&e.Monitored, &e.HasFile, &fileQuality, &e.SeriesID, &e.SeriesTitle, &e.Profile.Cutoff,
		&e.Profile.UpgradeAllowed, &items, &e.Runtime, &e.SeriesRuntime,
	); err != nil {
		return models.Episode{}, err
	}
	if err := json.Unmarshal(items, &e.Profile.Items); err != nil {
		return models.Episode{}, err
	}
	if airDate != nil {
		e.AirDate = *airDate
	}
	if fileQuality != nil {
		e.FileQuality = *fileQuality
	}
	return e, nil
}

// ListMissingEpisodes returns monitored episodes of monitored series with
// no file yet, mirroring Radarr's Wanted > Missing at episode granularity
// (a monitored *series* isn't itself missing -- its individual episodes
// are, see issue #251).
func ListMissingEpisodes(ctx context.Context, pool *pgxpool.Pool) ([]models.Episode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.monitored AND e.monitored AND NOT e.has_file AND e.air_date <= CURRENT_DATE
		ORDER BY sl.title ASC, s.season_number ASC, e.episode_number ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEpisodes(rows)
}

// ListMissingEpisodesForSeasons is ListMissingEpisodes narrowed to one
// series and a specific set of season numbers -- what issue #15 enqueues
// an immediate search for right after an approved TV request is synced
// into the library, rather than every episode of the whole show (a
// request only asked for the seasons it listed, same as the one Radarr/
// Sonarr would search right after an approval).
func ListMissingEpisodesForSeasons(ctx context.Context, pool *pgxpool.Pool, seriesID int, seasonNumbers []int) ([]models.Episode, error) {
	if len(seasonNumbers) == 0 {
		return nil, nil
	}
	// pgx's array codec is keyed to int32/int64, not Go's platform-width
	// int, so seasonNumbers is converted explicitly rather than passed as
	// []int directly.
	seasons32 := make([]int32, len(seasonNumbers))
	for i, n := range seasonNumbers {
		seasons32[i] = int32(n)
	}
	rows, err := pool.Query(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.id = $1 AND s.season_number = ANY($2) AND sl.monitored AND e.monitored AND NOT e.has_file AND e.air_date <= CURRENT_DATE
		ORDER BY s.season_number ASC, e.episode_number ASC
	`, seriesID, seasons32)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEpisodes(rows)
}

// ListEpisodesWithFilesForSeries returns every episode of seriesID that
// has a file -- the manual "Rename Files" action's (#392) per-series
// equivalent of renaming a movie: a series has no single file of its own,
// so renaming "the series" means renaming every episode it already has.
func ListEpisodesWithFilesForSeries(ctx context.Context, pool *pgxpool.Pool, seriesID int) ([]models.Episode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.id = $1 AND e.has_file
		ORDER BY s.season_number ASC, e.episode_number ASC
	`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEpisodes(rows)
}

// ListCutoffUnmetEpisodes returns episodes with a file below their series'
// quality profile cutoff, same rank comparison movie_library.go's
// ListCutoffUnmetMovies uses (models.QualityRank, not expressible in SQL
// over the fixed ladder).
func ListCutoffUnmetEpisodes(ctx context.Context, pool *pgxpool.Pool) ([]models.Episode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.monitored AND e.monitored AND e.has_file
		ORDER BY sl.title ASC, s.season_number ASC, e.episode_number ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all, err := collectEpisodes(rows)
	if err != nil {
		return nil, err
	}
	var out []models.Episode
	for _, e := range all {
		if e.Profile.CutoffUnmet(e.FileQuality) {
			e.CutoffUnmet = true
			out = append(out, e)
		}
	}
	return out, nil
}

// ListEpisodesForCalendar returns every monitored episode with a known air
// date, for the Calendar page's month grid -- read from the locally
// synced episode table rather than re-querying TMDB per view (unlike
// movies' own handleGetCalendar), since an episode's air date is already
// captured at sync time (see syncSeriesEpisodes) and episodes exist here
// specifically so Wanted/Calendar don't need a live TMDB round trip.
func ListEpisodesForCalendar(ctx context.Context, pool *pgxpool.Pool) ([]models.Episode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.monitored AND e.monitored AND e.air_date IS NOT NULL
		ORDER BY e.air_date ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEpisodes(rows)
}

// GetEpisodeByID looks up one episode by its own id -- what #252's
// autosearch job and grab endpoint resolve a Wanted row's episodeId to.
func GetEpisodeByID(ctx context.Context, pool *pgxpool.Pool, episodeID int) (models.Episode, error) {
	row := pool.QueryRow(ctx, `SELECT `+episodeColumns+` `+episodeFrom+` WHERE e.id = $1`, episodeID)
	e, err := scanEpisode(row)
	if err == pgx.ErrNoRows {
		return models.Episode{}, ErrNotFound
	}
	return e, err
}

// FindEpisode looks up one episode by its series/season/episode numbers --
// what Library Import's filename parser (SxxEyy) resolves a matched file
// to.
func FindEpisode(ctx context.Context, pool *pgxpool.Pool, seriesID, seasonNumber, episodeNumber int) (models.Episode, error) {
	row := pool.QueryRow(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.id = $1 AND s.season_number = $2 AND e.episode_number = $3
	`, seriesID, seasonNumber, episodeNumber)
	e, err := scanEpisode(row)
	if err == pgx.ErrNoRows {
		return models.Episode{}, ErrNotFound
	}
	return e, err
}

// MarkEpisodeImported sets an episode's file quality and marks it as
// having a file, the episode-level equivalent of MarkMovieImported. Once
// every monitored episode of the series has a file, it also marks the
// series AVAILABLE in the media table (see syncSeriesAvailability) instead
// of waiting on Plex's own scan -- the same single-source-of-truth fix
// MarkMovieImported makes for movies (issue #261).
func MarkEpisodeImported(ctx context.Context, pool *pgxpool.Pool, episodeID int, fileQuality string) error {
	var seasonID int
	err := pool.QueryRow(ctx, `
		UPDATE episode SET has_file = true, file_quality = $1
		WHERE id = $2
		RETURNING season_id
	`, fileQuality, episodeID).Scan(&seasonID)
	if err != nil {
		return err
	}

	var seriesID int
	if err := pool.QueryRow(ctx, `SELECT series_id FROM season WHERE id = $1`, seasonID).Scan(&seriesID); err != nil {
		return err
	}
	return syncSeriesAvailability(ctx, pool, seriesID)
}

// syncSeriesAvailability updates a series' media row once every aired,
// monitored episode has a file: AVAILABLE if no aired regular episode is
// missing at all, otherwise PARTIALLY_AVAILABLE (never downgrading).
func syncSeriesAvailability(ctx context.Context, pool *pgxpool.Pool, seriesID int) error {
	var tmdbID int
	var haveMonitored, haveAll bool
	err := pool.QueryRow(ctx, `
		SELECT sl.tmdb_id,
			NOT EXISTS (
				SELECT 1 FROM episode e JOIN season s ON s.id = e.season_id
				WHERE s.series_id = sl.id AND e.monitored AND NOT e.has_file AND e.air_date <= CURRENT_DATE
			),
			NOT EXISTS (
				SELECT 1 FROM episode e JOIN season s ON s.id = e.season_id
				WHERE s.series_id = sl.id AND s.season_number > 0 AND NOT e.has_file AND e.air_date <= CURRENT_DATE
			)
		FROM series_library sl WHERE sl.id = $1
	`, seriesID).Scan(&tmdbID, &haveMonitored, &haveAll)
	if err != nil || !haveMonitored {
		return err
	}
	if haveAll {
		_, _, err = MarkMediaAvailable(ctx, pool, "tv", tmdbID)
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO media (media_type, tmdb_id, status) VALUES ('tv', $1, $2)
		ON CONFLICT (media_type, tmdb_id) DO UPDATE SET status = $2, updated_at = now()
		WHERE media.status NOT IN ($3, $4)
	`, tmdbID, models.MediaStatusPartiallyAvailable, models.MediaStatusAvailable, models.MediaStatusBlocklisted)
	return err
}

func collectEpisodes(rows pgx.Rows) ([]models.Episode, error) {
	var out []models.Episode
	for rows.Next() {
		e, err := scanEpisode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetSeriesRuntime records the usual episode length of a series.
func SetSeriesRuntime(ctx context.Context, pool *pgxpool.Pool, seriesID, runtime int) error {
	_, err := pool.Exec(ctx, `UPDATE series_library SET runtime = $2 WHERE id = $1 AND $2 > 0`, seriesID, runtime)
	return err
}

// ListSeasonEpisodes returns the episodes of one season.
func ListSeasonEpisodes(ctx context.Context, pool *pgxpool.Pool, seriesID, seasonNumber int) ([]models.Episode, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+episodeColumns+` `+episodeFrom+`
		WHERE sl.id = $1 AND s.season_number = $2
		ORDER BY e.episode_number ASC
	`, seriesID, seasonNumber)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEpisodes(rows)
}

// SetEpisodeRuntime records the minutes of an episode.
func SetEpisodeRuntime(ctx context.Context, pool *pgxpool.Pool, episodeID, runtime int) error {
	_, err := pool.Exec(ctx, `UPDATE episode SET runtime = $2 WHERE id = $1`, episodeID, runtime)
	return err
}
