// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), files
// server/entity/Issue.ts and IssueComment.ts, and the IssueType/IssueStatus enums from
// server/constants/issue.ts, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally
// licensed under MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: schema + basic CRUD only -- the permission-boundary logic (who may view/manage
// others' issues) is #47's HTTP/service layer, not this repository's.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IssueType is the kind of problem an Issue reports. Numeric values match upstream's IssueType
// enum exactly.
type IssueType int16

const (
	IssueTypeVideo     IssueType = 1
	IssueTypeAudio     IssueType = 2
	IssueTypeSubtitles IssueType = 3
	IssueTypeOther     IssueType = 4
)

// IssueStatus tracks an Issue's resolution state. Numeric values match upstream's IssueStatus
// enum exactly.
type IssueStatus int16

const (
	IssueStatusOpen     IssueStatus = 1
	IssueStatusResolved IssueStatus = 2
)

// Issue is a user-reported problem with an already-available title (wrong audio/subtitle,
// video quality, etc.) -- unrelated to GitHub issues.
type Issue struct {
	ID             int64       `json:"id"`
	IssueType      IssueType   `json:"issueType"`
	Status         IssueStatus `json:"status"`
	ProblemSeason  int         `json:"problemSeason"`
	ProblemEpisode int         `json:"problemEpisode"`
	MediaID        int64       `json:"mediaId"`
	CreatedByID    int64       `json:"createdById"`
	ModifiedByID   *int64      `json:"modifiedById,omitempty"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
}

// IssueComment is one comment on an Issue's thread.
type IssueComment struct {
	ID        int64     `json:"id"`
	IssueID   int64     `json:"issueId"`
	UserID    int64     `json:"userId"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ErrIssueNotFound is returned by IssueRepository's lookups when no row matches.
var ErrIssueNotFound = errors.New("issue not found")

// IssueRepository is Castrarium's only access path to the issues and issue_comments tables.
type IssueRepository struct {
	pool *pgxpool.Pool
}

// NewIssueRepository builds an IssueRepository backed by pool.
func NewIssueRepository(pool *pgxpool.Pool) *IssueRepository {
	return &IssueRepository{pool: pool}
}

const issueColumns = `id, issue_type, status, problem_season, problem_episode, media_id, created_by_id, modified_by_id, created_at, updated_at`

// CreateIssue inserts a new Issue, open by default.
func (r *IssueRepository) CreateIssue(ctx context.Context, issueType IssueType, mediaID, createdByID int64, problemSeason, problemEpisode int) (*Issue, error) {
	stmt := `INSERT INTO issues (issue_type, status, problem_season, problem_episode, media_id, created_by_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING ` + issueColumns

	row := r.pool.QueryRow(ctx, stmt, issueType, IssueStatusOpen, problemSeason, problemEpisode, mediaID, createdByID)
	return scanIssue(row)
}

// GetIssueByID looks up an Issue by id. Returns ErrIssueNotFound if none matches.
func (r *IssueRepository) GetIssueByID(ctx context.Context, id int64) (*Issue, error) {
	stmt := `SELECT ` + issueColumns + ` FROM issues WHERE id = $1`
	row := r.pool.QueryRow(ctx, stmt, id)
	return scanIssue(row)
}

// ListIssuesByUserID lists every issue createdByID reported, most recent first.
func (r *IssueRepository) ListIssuesByUserID(ctx context.Context, createdByID int64) ([]*Issue, error) {
	stmt := `SELECT ` + issueColumns + ` FROM issues WHERE created_by_id = $1 ORDER BY id DESC`
	return queryIssues(ctx, r.pool, stmt, createdByID)
}

// ListAllIssues lists every issue, most recent first -- for an admin/manager view.
func (r *IssueRepository) ListAllIssues(ctx context.Context) ([]*Issue, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+issueColumns+` FROM issues ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("querying issues: %w", err)
	}
	defer rows.Close()
	return scanIssues(rows)
}

// UpdateIssueStatus sets status (and, if non-nil, modifiedByID) and returns the updated row.
// Returns ErrIssueNotFound if id doesn't exist.
func (r *IssueRepository) UpdateIssueStatus(ctx context.Context, id int64, status IssueStatus, modifiedByID *int64) (*Issue, error) {
	stmt := `UPDATE issues SET status = $2, modified_by_id = $3, updated_at = now()
		WHERE id = $1
		RETURNING ` + issueColumns

	row := r.pool.QueryRow(ctx, stmt, id, status, modifiedByID)
	return scanIssue(row)
}

const issueCommentColumns = `id, issue_id, user_id, message, created_at, updated_at`

// CreateComment adds a comment to issueID's thread.
func (r *IssueRepository) CreateComment(ctx context.Context, issueID, userID int64, message string) (*IssueComment, error) {
	stmt := `INSERT INTO issue_comments (issue_id, user_id, message)
		VALUES ($1, $2, $3)
		RETURNING ` + issueCommentColumns

	row := r.pool.QueryRow(ctx, stmt, issueID, userID, message)
	return scanIssueComment(row)
}

// ErrCommentNotFound is returned by comment lookups/mutations when no row matches.
var ErrCommentNotFound = errors.New("comment not found")

// GetCommentByID looks up a single comment, needed by the service layer to check ownership
// before allowing an edit/delete (#334).
func (r *IssueRepository) GetCommentByID(ctx context.Context, id int64) (*IssueComment, error) {
	stmt := `SELECT ` + issueCommentColumns + ` FROM issue_comments WHERE id = $1`
	row := r.pool.QueryRow(ctx, stmt, id)
	c, err := scanIssueComment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCommentNotFound
	}
	return c, err
}

// UpdateComment replaces id's message and bumps updated_at (#334) -- the frontend shows
// "(Edited)" whenever updated_at differs from created_at, matching Seerr's own convention.
func (r *IssueRepository) UpdateComment(ctx context.Context, id int64, message string) (*IssueComment, error) {
	stmt := `UPDATE issue_comments SET message = $2, updated_at = now() WHERE id = $1 RETURNING ` + issueCommentColumns
	row := r.pool.QueryRow(ctx, stmt, id, message)
	c, err := scanIssueComment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCommentNotFound
	}
	return c, err
}

// DeleteComment removes id entirely (#334). Returns ErrCommentNotFound if no row matched.
func (r *IssueRepository) DeleteComment(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM issue_comments WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting comment: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrCommentNotFound
	}
	return nil
}

// ListCommentsByIssueID lists every comment on issueID's thread, oldest first.
func (r *IssueRepository) ListCommentsByIssueID(ctx context.Context, issueID int64) ([]*IssueComment, error) {
	stmt := `SELECT ` + issueCommentColumns + ` FROM issue_comments WHERE issue_id = $1 ORDER BY id`
	rows, err := r.pool.Query(ctx, stmt, issueID)
	if err != nil {
		return nil, fmt.Errorf("querying issue comments: %w", err)
	}
	defer rows.Close()

	var comments []*IssueComment
	for rows.Next() {
		c, err := scanIssueComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading issue comments: %w", err)
	}
	return comments, nil
}

func queryIssues(ctx context.Context, pool *pgxpool.Pool, stmt string, arg int64) ([]*Issue, error) {
	rows, err := pool.Query(ctx, stmt, arg)
	if err != nil {
		return nil, fmt.Errorf("querying issues: %w", err)
	}
	defer rows.Close()
	return scanIssues(rows)
}

func scanIssues(rows pgx.Rows) ([]*Issue, error) {
	var issues []*Issue
	for rows.Next() {
		issue, err := scanIssue(rows)
		if err != nil {
			return nil, err
		}
		issues = append(issues, issue)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading issues: %w", err)
	}
	return issues, nil
}

func scanIssue(row pgx.Row) (*Issue, error) {
	var i Issue
	err := row.Scan(&i.ID, &i.IssueType, &i.Status, &i.ProblemSeason, &i.ProblemEpisode, &i.MediaID, &i.CreatedByID, &i.ModifiedByID, &i.CreatedAt, &i.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrIssueNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scanning issue row: %w", err)
	}
	return &i, nil
}

func scanIssueComment(row pgx.Row) (*IssueComment, error) {
	var c IssueComment
	err := row.Scan(&c.ID, &c.IssueID, &c.UserID, &c.Message, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("scanning issue comment row: %w", err)
	}
	return &c, nil
}
