package db

import (
	"context"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AddDownloadHistory records a grab/import/failure event for a movie, the
// Go equivalent of Radarr's own History row creation.
func AddDownloadHistory(ctx context.Context, pool *pgxpool.Pool, movieID int, eventType, sourceTitle, quality, torrentHash, indexerName string) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO download_history (movie_id, event_type, source_title, quality, torrent_hash, indexer_name)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, nullableInt(movieID), eventType, sourceTitle, quality, nullableString(torrentHash), nullableString(indexerName))
	return err
}

// AddMovieHistory is AddDownloadHistory with the event's details.
func AddMovieHistory(ctx context.Context, pool *pgxpool.Pool, movieID int, eventType, sourceTitle, quality, torrentHash, indexerName string, data models.HistoryData) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO download_history (movie_id, event_type, source_title, quality, torrent_hash, indexer_name, data)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, nullableInt(movieID), eventType, sourceTitle, quality, nullableString(torrentHash), nullableString(indexerName), data)
	return err
}

// GetHistoryEntry returns one history event.
func GetHistoryEntry(ctx context.Context, pool *pgxpool.Pool, id int) (models.DownloadHistoryEntry, error) {
	return scanDownloadHistoryEntry(pool.QueryRow(ctx, `
		SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+` WHERE dh.id = $1`, id))
}

// AddEpisodeDownloadHistory records a grab/import/failure event for an
// episode -- the Sonarr-equivalent counterpart to AddDownloadHistory (see
// issue #252), sharing the same table via episode_id rather than movie_id
// (see 0021_episode_download_history.sql).
func AddEpisodeDownloadHistory(ctx context.Context, pool *pgxpool.Pool, episodeID int, eventType, sourceTitle, quality, torrentHash, indexerName string, data ...models.HistoryData) error {
	var extra models.HistoryData
	if len(data) > 0 {
		extra = data[0]
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO download_history (episode_id, event_type, source_title, quality, torrent_hash, indexer_name, data)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, nullableInt(episodeID), eventType, sourceTitle, quality, nullableString(torrentHash), nullableString(indexerName), extra)
	return err
}

const downloadHistoryColumns = `
	dh.id, dh.movie_id, ml.title, dh.episode_id, sl.title, se.season_number, e.episode_number,
	dh.event_type, dh.source_title, dh.quality, dh.torrent_hash, dh.indexer_name, dh.created_at, dh.data
`

const downloadHistoryFrom = `
	FROM download_history dh
	LEFT JOIN movie_library ml ON ml.id = dh.movie_id
	LEFT JOIN episode e ON e.id = dh.episode_id
	LEFT JOIN season se ON se.id = e.season_id
	LEFT JOIN series_library sl ON sl.id = se.series_id
`

// downloadHistoryRow is satisfied by both pgx.Row (QueryRow) and pgx.Rows
// (Query, via its row-at-a-time Scan) -- scanDownloadHistoryEntry reads
// either the same way.
type downloadHistoryRow interface {
	Scan(dest ...any) error
}

func scanDownloadHistoryEntry(row downloadHistoryRow) (models.DownloadHistoryEntry, error) {
	var e models.DownloadHistoryEntry
	var movieID, episodeID, seasonNumber, episodeNumber *int
	var movieTitle, seriesTitle, torrentHash, indexerName *string
	if err := row.Scan(
		&e.ID, &movieID, &movieTitle, &episodeID, &seriesTitle, &seasonNumber, &episodeNumber,
		&e.EventType, &e.SourceTitle, &e.Quality, &torrentHash, &indexerName, &e.CreatedAt, &e.Data,
	); err != nil {
		return models.DownloadHistoryEntry{}, err
	}
	if movieID != nil {
		e.MovieID = *movieID
	}
	if movieTitle != nil {
		e.MovieTitle = *movieTitle
	}
	if episodeID != nil {
		e.EpisodeID = *episodeID
	}
	if seasonNumber != nil && episodeNumber != nil {
		e.SeasonNumber, e.EpisodeNumber = *seasonNumber, *episodeNumber
	}
	if seriesTitle != nil && seasonNumber != nil && episodeNumber != nil {
		e.SeriesTitle = fmt.Sprintf("%s - S%02dE%02d", *seriesTitle, *seasonNumber, *episodeNumber)
	}
	if torrentHash != nil {
		e.TorrentHash = *torrentHash
	}
	if indexerName != nil {
		e.IndexerName = *indexerName
	}
	return e, nil
}

// ListDownloadHistory returns the most recent history events (movie and
// episode both), joined with the library title where one still exists (a
// removed movie/series leaves its history rows behind with movie_id/
// episode_id now unset).
func ListDownloadHistory(ctx context.Context, pool *pgxpool.Pool, limit int) ([]models.DownloadHistoryEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := pool.Query(ctx, `SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+` ORDER BY dh.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.DownloadHistoryEntry
	for rows.Next() {
		e, err := scanDownloadHistoryEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// FindGrabbedHistoryByHash looks up the most recent "grabbed" history row
// for torrentHash -- used by the download-completion job to know which
// movie or episode a finished torrent belongs to.
func FindGrabbedHistoryByHash(ctx context.Context, pool *pgxpool.Pool, torrentHash string) (models.DownloadHistoryEntry, error) {
	row := pool.QueryRow(ctx, `
		SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+`
		WHERE dh.torrent_hash = $1 AND dh.event_type = $2
		  -- A grab since marked as failed is not imported.
		  AND NOT EXISTS (SELECT 1 FROM download_history f
		                  WHERE f.torrent_hash = dh.torrent_hash AND f.event_type = $3 AND f.id > dh.id)
		ORDER BY dh.created_at DESC
		LIMIT 1
	`, torrentHash, models.DownloadEventGrabbed, models.DownloadEventFailed)
	return scanDownloadHistoryEntry(row)
}

// FindLatestGrab returns movieID's single most recent history event, if it
// has one -- the duplicate-grab guard (see issue #262 and
// internal/httpapi.GrabMovieRelease): when that event is "grabbed", a
// release for this movie may already be downloading. A caller gets an
// error (including "no rows") whenever there is nothing to report, the
// same convention FindGrabbedHistoryByHash already uses.
func FindLatestGrab(ctx context.Context, pool *pgxpool.Pool, movieID int) (models.DownloadHistoryEntry, error) {
	row := pool.QueryRow(ctx, `
		SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+`
		WHERE dh.movie_id = $1 AND dh.event_type IN ('grabbed', 'imported', 'failed')
		ORDER BY dh.created_at DESC
		LIMIT 1
	`, movieID)
	return scanDownloadHistoryEntry(row)
}

// FindLatestEpisodeGrab is FindLatestGrab's episode-level counterpart.
func FindLatestEpisodeGrab(ctx context.Context, pool *pgxpool.Pool, episodeID int) (models.DownloadHistoryEntry, error) {
	row := pool.QueryRow(ctx, `
		SELECT `+downloadHistoryColumns+` `+downloadHistoryFrom+`
		WHERE dh.episode_id = $1
		ORDER BY dh.created_at DESC
		LIMIT 1
	`, episodeID)
	return scanDownloadHistoryEntry(row)
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// HasImportedHistory reports whether the torrent's files have been imported
// into the library.
func HasImportedHistory(ctx context.Context, pool *pgxpool.Pool, torrentHash string) (bool, error) {
	var found bool
	err := pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM download_history WHERE torrent_hash = $1 AND event_type = $2)`,
		torrentHash, models.DownloadEventImported,
	).Scan(&found)
	return found, err
}
