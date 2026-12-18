// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/entity/MediaRequest.ts and server/entity/SeasonRequest.ts, and the MediaRequestStatus
// enum from server/constants/media.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-15.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the persisted schema + basic CRUD are ported here (#42) --
// MediaRequest.ts's `request()`/`createRequest()` static method (quota checks, permission
// checks, override rules, auto-approval, duplicate-request detection, notification dispatch) is
// #44's job (Request workflow), not this repository's -- this type intentionally has no
// business-rule methods of its own, only storage. `tags` uses a native Postgres integer array
// instead of upstream's CSV-in-a-text-column transformer (a SQLite/TypeORM-specific workaround
// that doesn't apply here). MediaRequestStatus's numeric values match upstream's enum exactly.
package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MediaRequestStatus tracks a request's approval lifecycle. Numeric values match upstream's
// MediaRequestStatus enum exactly.
type MediaRequestStatus int16

const (
	MediaRequestStatusPending   MediaRequestStatus = 1
	MediaRequestStatusApproved  MediaRequestStatus = 2
	MediaRequestStatusDeclined  MediaRequestStatus = 3
	MediaRequestStatusFailed    MediaRequestStatus = 4
	MediaRequestStatusCompleted MediaRequestStatus = 5
)

// MediaRequest is one user's request for a Media title (or, for TV, specific seasons of one --
// see SeasonRequest). Castrarium's own mapping of Radarr/Sonarr-server/profile/root-folder
// selection to this request, and every rule about who may request what, lives in #44's Request
// workflow -- this type just stores whatever it's given.
type MediaRequest struct {
	ID                int64              `json:"id"`
	MediaID           int64              `json:"mediaId"`
	RequestedByID     int64              `json:"requestedById"`
	ModifiedByID      *int64             `json:"modifiedById,omitempty"`
	MediaType         MediaType          `json:"mediaType"`
	Status            MediaRequestStatus `json:"status"`
	Is4K              bool               `json:"is4k"`
	ServerID          *int64             `json:"serverId,omitempty"`
	ProfileID         *int64             `json:"profileId,omitempty"`
	RootFolder        *string            `json:"rootFolder,omitempty"`
	LanguageProfileID *int64             `json:"languageProfileId,omitempty"`
	Tags              []int64            `json:"tags,omitempty"`
	IsAutoRequest     bool               `json:"isAutoRequest"`
	IgnoreQuota       bool               `json:"ignoreQuota"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
}

// SeasonRequest is one requested season within a TV MediaRequest.
type SeasonRequest struct {
	ID           int64              `json:"id"`
	RequestID    int64              `json:"requestId"`
	SeasonNumber int                `json:"seasonNumber"`
	Status       MediaRequestStatus `json:"status"`
	CreatedAt    time.Time          `json:"createdAt"`
	UpdatedAt    time.Time          `json:"updatedAt"`
}

// ErrMediaRequestNotFound is returned by RequestRepository's lookups when no row matches.
var ErrMediaRequestNotFound = errors.New("media request not found")

// ErrSeasonRequestNotFound is returned by RequestRepository's season-request lookups when no
// row matches.
var ErrSeasonRequestNotFound = errors.New("season request not found")

// RequestRepository is Castrarium's only access path to the media_requests and season_requests
// tables.
type RequestRepository struct {
	pool *pgxpool.Pool
}

// NewRequestRepository builds a RequestRepository backed by pool.
func NewRequestRepository(pool *pgxpool.Pool) *RequestRepository {
	return &RequestRepository{pool: pool}
}

const mediaRequestColumns = `id, media_id, requested_by_id, modified_by_id, media_type, status, is_4k,
	          server_id, profile_id, root_folder, language_profile_id, tags,
	          is_auto_request, ignore_quota, created_at, updated_at`

// CountMediaRequests returns the total number of MediaRequest rows -- #270's About tab stat,
// matching Seerr's own totalRequests.
func (r *RequestRepository) CountMediaRequests(ctx context.Context) (int, error) {
	var count int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM media_requests`).Scan(&count); err != nil {
		return 0, fmt.Errorf("counting media requests: %w", err)
	}
	return count, nil
}

// CreateMediaRequest inserts req (ID/CreatedAt/UpdatedAt are ignored on input and populated from
// the inserted row) and returns the stored row.
func (r *RequestRepository) CreateMediaRequest(ctx context.Context, req MediaRequest) (*MediaRequest, error) {
	stmt := `INSERT INTO media_requests
		(media_id, requested_by_id, modified_by_id, media_type, status, is_4k,
		 server_id, profile_id, root_folder, language_profile_id, tags,
		 is_auto_request, ignore_quota)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING ` + mediaRequestColumns

	row := r.pool.QueryRow(ctx, stmt,
		req.MediaID, req.RequestedByID, req.ModifiedByID, req.MediaType, req.Status, req.Is4K,
		req.ServerID, req.ProfileID, req.RootFolder, req.LanguageProfileID, req.Tags,
		req.IsAutoRequest, req.IgnoreQuota,
	)
	return scanMediaRequest(row)
}

// GetMediaRequestByID looks up a MediaRequest by id. Returns ErrMediaRequestNotFound if none
// matches.
func (r *RequestRepository) GetMediaRequestByID(ctx context.Context, id int64) (*MediaRequest, error) {
	stmt := `SELECT ` + mediaRequestColumns + ` FROM media_requests WHERE id = $1`
	row := r.pool.QueryRow(ctx, stmt, id)
	return scanMediaRequest(row)
}

// ListMediaRequestsByMediaID lists every request against mediaID, most recent first.
func (r *RequestRepository) ListMediaRequestsByMediaID(ctx context.Context, mediaID int64) ([]*MediaRequest, error) {
	stmt := `SELECT ` + mediaRequestColumns + ` FROM media_requests WHERE media_id = $1 ORDER BY id DESC`
	return queryMediaRequests(ctx, r.pool, stmt, mediaID)
}

// ListMediaRequestsByUserID lists every request userID made, most recent first.
func (r *RequestRepository) ListMediaRequestsByUserID(ctx context.Context, userID int64) ([]*MediaRequest, error) {
	stmt := `SELECT ` + mediaRequestColumns + ` FROM media_requests WHERE requested_by_id = $1 ORDER BY id DESC`
	return queryMediaRequests(ctx, r.pool, stmt, userID)
}

// ListMediaRequestsOptions filters/sorts/paginates ListMediaRequests -- #161 (media type/status
// filters), #162 (sort), #163 (pagination).
type ListMediaRequestsOptions struct {
	// RequestedByID, when non-nil, restricts results to one user's own requests -- the
	// HTTP/service layer sets this for a requester who lacks ManageRequests/RequestView; nil
	// means every request in the system (the admin approve/decline queue, #91).
	RequestedByID *int64
	MediaType     *MediaType
	Status        *MediaRequestStatus
	// SortBy is "updatedAt" or anything else (including empty), which means "createdAt".
	SortBy     string
	Descending bool
	// Take <= 0 means no limit (every matching row).
	Take int
	Skip int
}

// ListMediaRequests lists requests matching opts, most recent first by default, alongside the
// total count of matching rows (before Take/Skip) for pagination. The caller (the HTTP/service
// layer) is responsible for checking the requester actually holds ManageRequests/RequestView
// before passing a nil RequestedByID; it isn't re-checked here.
func (r *RequestRepository) ListMediaRequests(ctx context.Context, opts ListMediaRequestsOptions) ([]*MediaRequest, int, error) {
	var (
		where []string
		args  []any
	)
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if opts.RequestedByID != nil {
		where = append(where, "requested_by_id = "+addArg(*opts.RequestedByID))
	}
	if opts.MediaType != nil {
		where = append(where, "media_type = "+addArg(*opts.MediaType))
	}
	if opts.Status != nil {
		where = append(where, "status = "+addArg(*opts.Status))
	}
	whereClause := ""
	if len(where) > 0 {
		whereClause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countStmt := `SELECT count(*) FROM media_requests` + whereClause
	if err := r.pool.QueryRow(ctx, countStmt, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting media requests: %w", err)
	}

	// sortColumn/direction are never user input directly interpolated -- SortBy/Descending are
	// matched against a fixed whitelist first, same pattern as internal/api/logs_settings.go's
	// levelsForFilter. Postgres has no way to bind a column/direction name as a query parameter.
	sortColumn := "created_at"
	if opts.SortBy == "updatedAt" {
		sortColumn = "updated_at"
	}
	direction := "ASC"
	if opts.Descending {
		direction = "DESC"
	}

	stmt := `SELECT ` + mediaRequestColumns + ` FROM media_requests` + whereClause +
		fmt.Sprintf(" ORDER BY %s %s, id %s", sortColumn, direction, direction)
	if opts.Take > 0 {
		stmt += " LIMIT " + addArg(opts.Take)
	}
	if opts.Skip > 0 {
		stmt += " OFFSET " + addArg(opts.Skip)
	}

	rows, err := r.pool.Query(ctx, stmt, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("querying media requests: %w", err)
	}
	defer rows.Close()

	var reqs []*MediaRequest
	for rows.Next() {
		req, err := scanMediaRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		reqs = append(reqs, req)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("reading media requests: %w", err)
	}
	return reqs, total, nil
}

// CountRecentRequestsByUser counts userID's requests of mediaType created at or after since,
// excluding declined ones -- #44's request-quota check. A declined request doesn't count
// against the user's quota, matching the intent of a quota (it limits how much a user has
// actually requested, not how many attempts they made).
func (r *RequestRepository) CountRecentRequestsByUser(ctx context.Context, userID int64, mediaType MediaType, since time.Time) (int, error) {
	const stmt = `SELECT count(*) FROM media_requests
		WHERE requested_by_id = $1 AND media_type = $2 AND status != $3 AND created_at >= $4`
	var n int
	if err := r.pool.QueryRow(ctx, stmt, userID, mediaType, MediaRequestStatusDeclined, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting recent requests: %w", err)
	}
	return n, nil
}

// UpdateMediaRequestStatus sets status (and, if non-nil, modifiedByID -- the admin who
// approved/declined it) and returns the updated row. Returns ErrMediaRequestNotFound if id
// doesn't exist.
func (r *RequestRepository) UpdateMediaRequestStatus(ctx context.Context, id int64, status MediaRequestStatus, modifiedByID *int64) (*MediaRequest, error) {
	stmt := `UPDATE media_requests SET status = $2, modified_by_id = $3, updated_at = now()
		WHERE id = $1
		RETURNING ` + mediaRequestColumns

	row := r.pool.QueryRow(ctx, stmt, id, status, modifiedByID)
	return scanMediaRequest(row)
}

// DeleteMediaRequest removes id's row entirely, cascading to its season requests. Returns
// ErrMediaRequestNotFound if no row matched.
func (r *RequestRepository) DeleteMediaRequest(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM media_requests WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting media request: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMediaRequestNotFound
	}
	return nil
}

const seasonRequestColumns = `id, request_id, season_number, status, created_at, updated_at`

// CreateSeasonRequest inserts a new SeasonRequest row under requestID.
func (r *RequestRepository) CreateSeasonRequest(ctx context.Context, requestID int64, seasonNumber int, status MediaRequestStatus) (*SeasonRequest, error) {
	stmt := `INSERT INTO season_requests (request_id, season_number, status)
		VALUES ($1, $2, $3)
		RETURNING ` + seasonRequestColumns

	row := r.pool.QueryRow(ctx, stmt, requestID, seasonNumber, status)
	return scanSeasonRequest(row)
}

// ListSeasonRequestsByRequestID lists every season requested under requestID, ordered by season
// number.
func (r *RequestRepository) ListSeasonRequestsByRequestID(ctx context.Context, requestID int64) ([]*SeasonRequest, error) {
	stmt := `SELECT ` + seasonRequestColumns + ` FROM season_requests WHERE request_id = $1 ORDER BY season_number`
	rows, err := r.pool.Query(ctx, stmt, requestID)
	if err != nil {
		return nil, fmt.Errorf("querying season requests: %w", err)
	}
	defer rows.Close()

	var seasonRequests []*SeasonRequest
	for rows.Next() {
		sr, err := scanSeasonRequest(rows)
		if err != nil {
			return nil, err
		}
		seasonRequests = append(seasonRequests, sr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading season requests: %w", err)
	}
	return seasonRequests, nil
}

func queryMediaRequests(ctx context.Context, pool *pgxpool.Pool, stmt string, arg int64) ([]*MediaRequest, error) {
	rows, err := pool.Query(ctx, stmt, arg)
	if err != nil {
		return nil, fmt.Errorf("querying media requests: %w", err)
	}
	defer rows.Close()

	var requests []*MediaRequest
	for rows.Next() {
		req, err := scanMediaRequest(rows)
		if err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading media requests: %w", err)
	}
	return requests, nil
}

func scanMediaRequest(row pgx.Row) (*MediaRequest, error) {
	var req MediaRequest
	err := row.Scan(
		&req.ID, &req.MediaID, &req.RequestedByID, &req.ModifiedByID, &req.MediaType, &req.Status, &req.Is4K,
		&req.ServerID, &req.ProfileID, &req.RootFolder, &req.LanguageProfileID, &req.Tags,
		&req.IsAutoRequest, &req.IgnoreQuota, &req.CreatedAt, &req.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMediaRequestNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning media request row: %w", err)
	}
	return &req, nil
}

func scanSeasonRequest(row pgx.Row) (*SeasonRequest, error) {
	var sr SeasonRequest
	err := row.Scan(&sr.ID, &sr.RequestID, &sr.SeasonNumber, &sr.Status, &sr.CreatedAt, &sr.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrSeasonRequestNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning season request row: %w", err)
	}
	return &sr, nil
}
