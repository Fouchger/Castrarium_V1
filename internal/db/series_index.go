package db

import (
	"context"
	"strings"
	"time"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ListSeriesIndex returns the library with the statistics, seasons and tags
// Sonarr's Series index works from.
func ListSeriesIndex(ctx context.Context, pool *pgxpool.Pool) ([]models.SeriesIndexItem, error) {
	library, err := ListSeriesLibrary(ctx, pool)
	if err != nil {
		return nil, err
	}
	items := make([]models.SeriesIndexItem, len(library))
	byID := make(map[int]*models.SeriesIndexItem, len(library))
	for i, entry := range library {
		items[i] = models.SeriesIndexItem{SeriesLibraryEntry: entry, Seasons: []models.SeriesIndexSeason{}, Tags: []int{}}
		items[i].Statistics.Qualities = []string{}
		byID[entry.ID] = &items[i]
	}

	seasons, err := pool.Query(ctx, `SELECT series_id, season_number, monitored FROM season ORDER BY series_id, season_number`)
	if err != nil {
		return nil, err
	}
	defer seasons.Close()
	for seasons.Next() {
		var seriesID int
		var season models.SeriesIndexSeason
		if err := seasons.Scan(&seriesID, &season.SeasonNumber, &season.Monitored); err != nil {
			return nil, err
		}
		if item := byID[seriesID]; item != nil {
			item.Seasons = append(item.Seasons, season)
		}
	}
	if err := seasons.Err(); err != nil {
		return nil, err
	}

	episodes, err := pool.Query(ctx, `
		SELECT s.series_id, s.season_number, e.monitored, e.has_file, e.air_date,
		       COALESCE(e.file_quality, ''), e.file_size
		FROM episode e JOIN season s ON s.id = e.season_id`)
	if err != nil {
		return nil, err
	}
	defer episodes.Close()

	today := time.Now().Truncate(24 * time.Hour)
	qualities := map[int]map[string]bool{}
	for episodes.Next() {
		var seriesID, seasonNumber int
		var monitored, hasFile bool
		var airDate *time.Time
		var quality string
		var size int64
		if err := episodes.Scan(&seriesID, &seasonNumber, &monitored, &hasFile, &airDate, &quality, &size); err != nil {
			return nil, err
		}
		item := byID[seriesID]
		if item == nil {
			continue
		}
		var season *models.SeriesIndexSeason
		for i := range item.Seasons {
			if item.Seasons[i].SeasonNumber == seasonNumber {
				season = &item.Seasons[i]
			}
		}
		if season == nil {
			continue
		}
		aired := airDate != nil && airDate.Before(today)
		for _, st := range []*models.SeriesStatistics{&item.Statistics, &season.Statistics} {
			st.TotalEpisodeCount++
			if monitored {
				st.MonitoredEpisodeCount++
			}
			// Sonarr counts an episode once it is wanted and has aired, or
			// when there is a file for it anyway.
			if (monitored && aired) || hasFile {
				st.EpisodeCount++
			}
			if hasFile {
				st.EpisodeFileCount++
				st.SizeOnDisk += size
			}
		}
		if hasFile && quality != "" {
			if qualities[seriesID] == nil {
				qualities[seriesID] = map[string]bool{}
			}
			if !qualities[seriesID][quality] {
				qualities[seriesID][quality] = true
				item.Statistics.Qualities = append(item.Statistics.Qualities, quality)
			}
		}
		if airDate != nil {
			day := airDate.Format("2006-01-02")
			if aired {
				if day > item.PreviousAiring {
					item.PreviousAiring = day
				}
			} else if monitored && (item.NextAiring == "" || day < item.NextAiring) {
				item.NextAiring = day
			}
		}
	}
	if err := episodes.Err(); err != nil {
		return nil, err
	}

	tags, err := pool.Query(ctx, `SELECT series_id, tag_id FROM series_tag ORDER BY tag_id`)
	if err != nil {
		return nil, err
	}
	defer tags.Close()
	for tags.Next() {
		var seriesID, tagID int
		if err := tags.Scan(&seriesID, &tagID); err != nil {
			return nil, err
		}
		if item := byID[seriesID]; item != nil {
			item.Tags = append(item.Tags, tagID)
		}
	}

	for i := range items {
		for _, season := range items[i].Seasons {
			if season.SeasonNumber > 0 {
				items[i].Statistics.SeasonCount++
			}
		}
	}
	return items, tags.Err()
}

// SeriesMetadata is what a refresh reads from TMDB.
type SeriesMetadata struct {
	Title, PosterPath, Status, Network, Certification string
	OriginalLanguage, OriginalCountry                 string
	Genres                                            []string
	Rating                                            float64
}

// SetSeriesMetadata stores a refresh. The title is left alone: it decides the
// folder name of a series with no recorded folder.
func SetSeriesMetadata(ctx context.Context, pool *pgxpool.Pool, id int, m SeriesMetadata) error {
	if m.Genres == nil {
		m.Genres = []string{}
	}
	_, err := pool.Exec(ctx, `
		UPDATE series_library SET
			poster_path = COALESCE(NULLIF($1, ''), poster_path), status = $2, network = $3,
			certification = $4, original_language = $5, original_country = $6, genres = $7,
			rating = $8, metadata_refreshed_at = now()
		WHERE id = $9`,
		m.PosterPath, m.Status, m.Network, m.Certification, m.OriginalLanguage,
		m.OriginalCountry, m.Genres, m.Rating, id)
	return err
}

// ListUnrefreshedSeriesIDs returns series added before their metadata was
// ever read.
func ListUnrefreshedSeriesIDs(ctx context.Context, pool *pgxpool.Pool) ([]int, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM series_library WHERE metadata_refreshed_at IS NULL ORDER BY id`)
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

// UpdateSeries saves the fields Sonarr's Edit dialogs change.
func UpdateSeries(ctx context.Context, pool *pgxpool.Pool, s models.SeriesLibraryEntry) error {
	_, err := pool.Exec(ctx, `
		UPDATE series_library SET
			monitored = $1, monitor_new_items = $2, season_folder = $3, quality_profile_id = $4,
			series_type = $5, metadata_language = $6, root_folder = $7, folder_path = NULLIF($8, '')
		WHERE id = $9`,
		s.Monitored, s.MonitorNewItems, s.SeasonFolder, s.QualityProfileID,
		s.SeriesType, s.Language, s.RootFolder, s.FolderPath, s.ID)
	return err
}

// ListEpisodeFiles returns a series' recorded files: each path with the episodes it holds.
func ListEpisodeFiles(ctx context.Context, pool *pgxpool.Pool, seriesID int) (map[string][]int, error) {
	rows, err := pool.Query(ctx, `
		SELECT e.file_path, e.id FROM episode e
		JOIN season s ON s.id = e.season_id
		WHERE s.series_id = $1 AND e.has_file AND e.file_path <> ''`, seriesID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[string][]int{}
	for rows.Next() {
		var path string
		var id int
		if err := rows.Scan(&path, &id); err != nil {
			return nil, err
		}
		files[path] = append(files[path], id)
	}
	return files, rows.Err()
}

// SetEpisodeFile records where an episode's file is and how big it is.
func SetEpisodeFile(ctx context.Context, pool *pgxpool.Pool, episodeID int, path string, size int64) error {
	_, err := pool.Exec(ctx, `UPDATE episode SET file_path = $1, file_size = $2 WHERE id = $3`, path, size, episodeID)
	return err
}

// ListTags returns every tag.
func ListTags(ctx context.Context, pool *pgxpool.Pool) ([]models.Tag, error) {
	rows, err := pool.Query(ctx, `SELECT id, label FROM tag ORDER BY label`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Tag{}
	for rows.Next() {
		var t models.Tag
		if err := rows.Scan(&t.ID, &t.Label); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AddTag returns the tag with label, creating it if needed. Labels are lower
// case, as in Sonarr.
func AddTag(ctx context.Context, pool *pgxpool.Pool, label string) (models.Tag, error) {
	t := models.Tag{Label: strings.ToLower(strings.TrimSpace(label))}
	err := pool.QueryRow(ctx, `
		INSERT INTO tag (label) VALUES ($1)
		ON CONFLICT (label) DO UPDATE SET label = EXCLUDED.label
		RETURNING id`, t.Label).Scan(&t.ID)
	return t, err
}

// ApplySeriesTags adds, removes or replaces a series' tags.
func ApplySeriesTags(ctx context.Context, pool *pgxpool.Pool, seriesID int, tags []int, apply string) error {
	switch apply {
	case "remove":
		_, err := pool.Exec(ctx, `DELETE FROM series_tag WHERE series_id = $1 AND tag_id = ANY($2)`, seriesID, tags)
		return err
	case "replace":
		if _, err := pool.Exec(ctx, `DELETE FROM series_tag WHERE series_id = $1`, seriesID); err != nil {
			return err
		}
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO series_tag (series_id, tag_id)
		SELECT $1, id FROM tag WHERE id = ANY($2)
		ON CONFLICT DO NOTHING`, seriesID, tags)
	return err
}
