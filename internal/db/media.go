package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const mediaColumns = `id, media_type, tmdb_id, status, status4k, created_at, updated_at`

// ErrDuplicateRequest mirrors upstream's DuplicateMediaRequestError: a
// request for this title already exists and isn't declined or completed.
var ErrDuplicateRequest = errors.New("request for this media already exists")

// ErrBlocklistedMedia mirrors upstream's BlocklistedMediaError.
var ErrBlocklistedMedia = errors.New("this media is blocklisted")

// ErrMediaAvailable refuses a request for a movie which is already available.
var ErrMediaAvailable = errors.New("this movie is already available")

// CountMedia returns the total number of media items tracked, for Settings
// > About.
func CountMedia(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM media`).Scan(&count)
	return count, err
}

// DeleteMedia removes a media record (and, via ON DELETE CASCADE, its
// requests and season rows), mirroring Seerr's mediaRoutes.delete('/:id').
// Used to clear a stuck/broken entry, e.g. from the frontend's ErrorCard
// "Clear Data" button (#292).
func DeleteMedia(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM media WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CountMediaRequests returns the total number of requests ever made, for
// Settings > About.
func CountMediaRequests(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM media_request`).Scan(&count)
	return count, err
}

func scanMedia(row pgx.Row) (models.Media, error) {
	var m models.Media
	err := row.Scan(&m.ID, &m.MediaType, &m.TmdbID, &m.Status, &m.Status4k, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return models.Media{}, err
	}
	m.DownloadStatus = []any{}
	m.DownloadStatus4k = []any{}
	m.Watchlists = []any{}
	return m, nil
}

// GetMediaByTmdb returns the media row for a tmdbId+mediaType pair, or
// ErrNotFound if nothing has been requested/tracked for it yet. For TV it
// also attaches any per-season availability rows (see GetMediaSeasons).
func GetMediaByTmdb(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (models.Media, error) {
	row := pool.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE media_type = $1 AND tmdb_id = $2`, mediaType, tmdbID)
	m, err := scanMedia(row)
	if err == pgx.ErrNoRows {
		return models.Media{}, ErrNotFound
	}
	if err != nil {
		return models.Media{}, err
	}
	if mediaType == "tv" {
		if seasons, err := GetMediaSeasons(ctx, pool, m.ID); err == nil {
			m.Seasons = seasons
		}
	}
	return m, nil
}

// GetRelatedMedia batches a lookup of media rows for a set of tmdbId+mediaType
// pairs, keyed by "mediaType:tmdbId", mirroring Media.getRelatedMedia.
func GetRelatedMedia(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbIDs []int) (map[int]models.Media, error) {
	out := map[int]models.Media{}
	if len(tmdbIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT `+mediaColumns+` FROM media WHERE media_type = $1 AND tmdb_id = ANY($2)`, mediaType, tmdbIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out[m.TmdbID] = m
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Attach active-request info (pending or approved) per media row.
	for tmdbID, m := range out {
		var hasActive bool
		pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_request WHERE media_id = $1 AND status IN (1,2))`, m.ID).Scan(&hasActive)
		m.HasActiveRequest = hasActive
		out[tmdbID] = m
	}
	return out, nil
}

// MarkMediaAvailable upserts a media row for a tmdbId+mediaType pair and
// sets its status to AVAILABLE, the Go equivalent of the Plex scanner's
// Media.getRelatedMedia()-then-save() upsert. A blocklisted title stays
// blocklisted. changed reports whether this call made the title available.
func MarkMediaAvailable(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int) (media models.Media, changed bool, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.Media{}, false, err
	}
	defer tx.Rollback(ctx)

	media, err = getOrCreateMedia(ctx, tx, mediaType, tmdbID)
	if err != nil {
		return models.Media{}, false, err
	}

	if media.Status != models.MediaStatusAvailable && media.Status != models.MediaStatusBlocklisted {
		if _, err := tx.Exec(ctx, `UPDATE media SET status = $2, updated_at = now() WHERE id = $1`, media.ID, models.MediaStatusAvailable); err != nil {
			return models.Media{}, false, err
		}
		media.Status = models.MediaStatusAvailable
		changed = true
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Media{}, false, err
	}
	return media, changed, nil
}

// ListMedia returns a page of media rows, the Go equivalent of upstream's
// GET /media (mediaRoutes.get('/')). filter mirrors upstream's status
// filters (available/partial/allavailable/processing/pending, "" for none).
// sort is "modified" (updated_at desc), "mediaAdded", or "" (id desc).
//
// Upstream's "mediaAdded" sort orders by Media.mediaAddedAt, the date Plex
// itself added the title — a column this rewrite's media table doesn't
// have yet. created_at (when the scanner first wrote the row) is used as
// the closest available proxy.
func ListMedia(ctx context.Context, pool *pgxpool.Pool, filter, sort string, skip, take int) ([]models.Media, int, error) {
	where := ""
	switch filter {
	case "available":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusAvailable)
	case "partial":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusPartiallyAvailable)
	case "allavailable":
		where = fmt.Sprintf("WHERE status IN (%d, %d)", models.MediaStatusAvailable, models.MediaStatusPartiallyAvailable)
	case "processing":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusProcessing)
	case "pending":
		where = fmt.Sprintf("WHERE status = %d", models.MediaStatusPending)
	}

	order := "id DESC"
	switch sort {
	case "modified":
		order = "updated_at DESC"
	case "mediaAdded":
		order = "created_at DESC"
	}

	var total int
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM media %s`, where)).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT `+mediaColumns+` FROM media %s
		ORDER BY %s LIMIT $1 OFFSET $2`, where, order), take, skip)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []models.Media
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func getOrCreateMedia(ctx context.Context, tx pgx.Tx, mediaType string, tmdbID int) (models.Media, error) {
	row := tx.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE media_type = $1 AND tmdb_id = $2`, mediaType, tmdbID)
	m, err := scanMedia(row)
	if err == nil {
		return m, nil
	}
	if err != pgx.ErrNoRows {
		return models.Media{}, err
	}
	row = tx.QueryRow(ctx, `INSERT INTO media (media_type, tmdb_id) VALUES ($1, $2) RETURNING `+mediaColumns, mediaType, tmdbID)
	return scanMedia(row)
}

// CreateRequest creates a pending request for a movie or tv show, creating
// the backing media row if one doesn't exist yet, and marks the media as
// PENDING, mirroring upstream's MediaRequest creation flow.
func CreateRequest(ctx context.Context, pool *pgxpool.Pool, mediaType string, tmdbID int, seasons []int, requestedByID int, autoApprove bool) (models.MediaRequest, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.MediaRequest{}, err
	}
	defer tx.Rollback(ctx)

	media, err := getOrCreateMedia(ctx, tx, mediaType, tmdbID)
	if err != nil {
		return models.MediaRequest{}, err
	}

	if media.Status == models.MediaStatusBlocklisted {
		return models.MediaRequest{}, ErrBlocklistedMedia
	}
	// A movie the media server already has would be downloaded a second time.
	if mediaType == "movie" && media.Status == models.MediaStatusAvailable {
		return models.MediaRequest{}, ErrMediaAvailable
	}

	active, err := activeRequestSeasons(ctx, tx, media.ID)
	if err != nil {
		return models.MediaRequest{}, err
	}
	seasons, ok := unrequestedSeasons(mediaType, seasons, active)
	if !ok {
		return models.MediaRequest{}, ErrDuplicateRequest
	}

	var seasonsJSON []byte
	if len(seasons) > 0 {
		seasonsJSON, _ = json.Marshal(seasons)
	}

	status := models.RequestStatusPending
	mediaStatus := models.MediaStatusPending
	var modifiedByID any
	if autoApprove {
		status = models.RequestStatusApproved
		mediaStatus = models.MediaStatusProcessing
		modifiedByID = requestedByID
	}

	var reqID int
	err = tx.QueryRow(ctx, `
		INSERT INTO media_request (media_id, media_type, status, seasons, requested_by_id, modified_by_id)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		media.ID, mediaType, status, seasonsJSON, requestedByID, modifiedByID,
	).Scan(&reqID)
	if err != nil {
		return models.MediaRequest{}, err
	}

	if media.Status == models.MediaStatusUnknown || media.Status == models.MediaStatusDeleted || autoApprove {
		if err := setOpenMediaStatus(ctx, tx, media.ID, mediaStatus); err != nil {
			return models.MediaRequest{}, err
		}
	}

	for _, seasonNumber := range seasons {
		if err := upsertMediaSeasonStatus(ctx, tx, media.ID, seasonNumber, mediaStatus); err != nil {
			return models.MediaRequest{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return models.MediaRequest{}, err
	}

	return GetRequestByID(ctx, pool, reqID)
}

const requestColumns = `mr.id, mr.media_id, mr.media_type, mr.status, mr.is4k, mr.seasons, mr.requested_by_id, mr.modified_by_id, mr.created_at, mr.updated_at`

func scanRequest(row pgx.Row) (models.MediaRequest, error) {
	var r models.MediaRequest
	var seasonsJSON []byte
	err := row.Scan(&r.ID, &r.MediaID, &r.MediaType, &r.Status, &r.Is4k, &seasonsJSON, &r.RequestedByID, &r.ModifiedByID, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return models.MediaRequest{}, err
	}
	if len(seasonsJSON) > 0 {
		json.Unmarshal(seasonsJSON, &r.Seasons)
	}
	return r, nil
}

func hydrateRequest(ctx context.Context, pool *pgxpool.Pool, r models.MediaRequest) (models.MediaRequest, error) {
	requester, err := GetUserByID(ctx, pool, r.RequestedByID)
	if err == nil {
		r.RequestedBy = requester.Public()
	}
	if r.ModifiedByID != nil {
		if modifier, err := GetUserByID(ctx, pool, *r.ModifiedByID); err == nil {
			public := modifier.Public()
			r.ModifiedBy = &public
		}
	}
	mediaRow := pool.QueryRow(ctx, `SELECT `+mediaColumns+` FROM media WHERE id = $1`, r.MediaID)
	if m, err := scanMedia(mediaRow); err == nil {
		r.Media = &m
	}
	return r, nil
}

// GetActiveRequestsForMedia returns a media row's pending/approved requests
// (hydrated with RequestedBy), used to notify each requester once their
// title becomes available.
func GetActiveRequestsForMedia(ctx context.Context, pool *pgxpool.Pool, mediaID int) ([]models.MediaRequest, error) {
	rows, err := pool.Query(ctx, `
		SELECT `+requestColumns+` FROM media_request mr
		WHERE mr.media_id = $1 AND mr.status IN ($2, $3)`,
		mediaID, models.RequestStatusPending, models.RequestStatusApproved,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MediaRequest
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		hydrated, err := hydrateRequest(ctx, pool, r)
		if err != nil {
			return nil, err
		}
		out = append(out, hydrated)
	}
	return out, rows.Err()
}

func GetRequestByID(ctx context.Context, pool *pgxpool.Pool, id int) (models.MediaRequest, error) {
	row := pool.QueryRow(ctx, `SELECT `+requestColumns+` FROM media_request mr WHERE mr.id = $1`, id)
	r, err := scanRequest(row)
	if err != nil {
		if err == pgx.ErrNoRows {
			return models.MediaRequest{}, ErrNotFound
		}
		return models.MediaRequest{}, err
	}
	return hydrateRequest(ctx, pool, r)
}

// ListRequests returns requests matching filter/mediaType, most recent (or
// last modified) first, with pagination — mirroring Seerr's
// requestRoutes.get('/') filter/mediaStatus/sort combination. requestedBy
// restricts to one user's own requests (0 for no restriction).
func ListRequests(ctx context.Context, pool *pgxpool.Pool, filter, mediaType, sort, sortDirection string, requestedBy, skip, take int) ([]models.MediaRequest, int, error) {
	var statusFilter []int
	switch filter {
	case "approved", "processing":
		statusFilter = []int{models.RequestStatusApproved}
	case "pending":
		statusFilter = []int{models.RequestStatusPending}
	case "unavailable":
		statusFilter = []int{models.RequestStatusPending, models.RequestStatusApproved}
	case "failed":
		statusFilter = []int{models.RequestStatusFailed}
	case "completed", "available", "deleted":
		statusFilter = []int{models.RequestStatusCompleted}
	default:
		statusFilter = []int{models.RequestStatusPending, models.RequestStatusApproved, models.RequestStatusDeclined, models.RequestStatusFailed, models.RequestStatusCompleted}
	}

	var mediaStatusFilter []int
	switch filter {
	case "available":
		mediaStatusFilter = []int{models.MediaStatusAvailable}
	case "processing", "unavailable":
		mediaStatusFilter = []int{models.MediaStatusUnknown, models.MediaStatusPending, models.MediaStatusProcessing, models.MediaStatusPartiallyAvailable}
	case "deleted":
		mediaStatusFilter = []int{models.MediaStatusDeleted}
	default:
		mediaStatusFilter = []int{models.MediaStatusUnknown, models.MediaStatusPending, models.MediaStatusProcessing, models.MediaStatusPartiallyAvailable, models.MediaStatusAvailable, models.MediaStatusDeleted}
	}

	sortCol := "mr.id"
	switch sort {
	case "modified":
		sortCol = "mr.updated_at"
	case "added":
		sortCol = "mr.created_at"
	}
	dir := "DESC"
	if sortDirection == "asc" {
		dir = "ASC"
	}

	where := `WHERE mr.status = ANY($1) AND
		((mr.is4k = false AND m.status = ANY($2)) OR (mr.is4k = true AND m.status4k = ANY($2)))`
	args := []any{statusFilter, mediaStatusFilter}

	if mediaType == "movie" || mediaType == "tv" {
		args = append(args, mediaType)
		where += fmt.Sprintf(" AND mr.media_type = $%d", len(args))
	}
	if requestedBy > 0 {
		args = append(args, requestedBy)
		where += fmt.Sprintf(" AND mr.requested_by_id = $%d", len(args))
	}

	var total int
	countSQL := `SELECT count(*) FROM media_request mr JOIN media m ON m.id = mr.media_id ` + where
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listArgs := append(append([]any{}, args...), take, skip)
	listSQL := fmt.Sprintf(`
		SELECT %s FROM media_request mr JOIN media m ON m.id = mr.media_id %s
		ORDER BY %s %s LIMIT $%d OFFSET $%d`, requestColumns, where, sortCol, dir, len(listArgs)-1, len(listArgs))
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var requests []models.MediaRequest
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		requests = append(requests, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	for i, r := range requests {
		hydrated, err := hydrateRequest(ctx, pool, r)
		if err != nil {
			return nil, 0, err
		}
		requests[i] = hydrated
	}

	return requests, total, nil
}

// DeleteRequest deletes a request. If no other active request remains for
// its media, the media row's status reverts to UNKNOWN (or the season is
// dropped from a partially-available show), mirroring upstream's
// MediaRequest.remove hook.
func DeleteRequest(ctx context.Context, pool *pgxpool.Pool, requestID int) error {
	req, err := GetRequestByID(ctx, pool, requestID)
	if err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM media_request WHERE id = $1`, requestID); err != nil {
		return err
	}

	var otherActive bool
	tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_request WHERE media_id = $1 AND status IN (1,2))`, req.MediaID).Scan(&otherActive)
	if !otherActive {
		if err := resetMediaStatus(ctx, tx, req.MediaID, req.Is4k); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// UpdateRequestStatus approves or declines a request, updating the backing
// media row's status to reflect it (PROCESSING on approve, back to UNKNOWN
// on decline if no other active request remains).
func UpdateRequestStatus(ctx context.Context, pool *pgxpool.Pool, requestID, status, modifiedByID int) (models.MediaRequest, error) {
	req, err := GetRequestByID(ctx, pool, requestID)
	if err != nil {
		return models.MediaRequest{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return models.MediaRequest{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE media_request SET status = $2, modified_by_id = $3, updated_at = now() WHERE id = $1`, requestID, status, modifiedByID); err != nil {
		return models.MediaRequest{}, err
	}

	mediaStatus := models.MediaStatusPending
	if status == models.RequestStatusApproved {
		mediaStatus = models.MediaStatusProcessing
	} else if status == models.RequestStatusDeclined {
		var otherActive, otherApproved bool
		if err := tx.QueryRow(ctx, `
			SELECT count(*) > 0, count(*) FILTER (WHERE status = $3) > 0 FROM media_request
			WHERE media_id = $1 AND id != $2 AND status IN (1,2)`,
			req.MediaID, requestID, models.RequestStatusApproved,
		).Scan(&otherActive, &otherApproved); err != nil {
			return models.MediaRequest{}, err
		}
		switch {
		case !otherActive:
			mediaStatus = models.MediaStatusUnknown
		case otherApproved:
			mediaStatus = models.MediaStatusProcessing
		}
	}
	if mediaStatus == models.MediaStatusUnknown {
		err = resetMediaStatus(ctx, tx, req.MediaID, req.Is4k)
	} else {
		err = setOpenMediaStatus(ctx, tx, req.MediaID, mediaStatus)
	}
	if err != nil {
		return models.MediaRequest{}, err
	}

	for _, seasonNumber := range req.Seasons {
		seasonStatus := mediaStatus
		if status == models.RequestStatusDeclined {
			var otherActiveForSeason bool
			tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM media_request
					WHERE media_id = $1 AND id != $2 AND status IN (1,2) AND seasons @> to_jsonb($3::int))`,
				req.MediaID, requestID, seasonNumber,
			).Scan(&otherActiveForSeason)
			if !otherActiveForSeason {
				seasonStatus = models.MediaStatusUnknown
			} else {
				seasonStatus = models.MediaStatusPending
			}
		}
		if err := upsertMediaSeasonStatus(ctx, tx, req.MediaID, seasonNumber, seasonStatus); err != nil {
			return models.MediaRequest{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return models.MediaRequest{}, err
	}
	return GetRequestByID(ctx, pool, requestID)
}
