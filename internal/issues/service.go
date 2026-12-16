// Adapted from seerr-team/seerr (https://github.com/seerr-team/seerr), file server/routes/
// issue.ts and issueComment.ts (directory listing read this session; permission-boundary logic
// adapted, not transliterated), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally
// licensed under MIT. Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
package issues

import (
	"context"
	"errors"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/auth"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

// ErrPermissionDenied is returned when the requester lacks CreateIssues (to report a problem)
// or ManageIssues (to resolve/reopen one, or view someone else's).
var ErrPermissionDenied = errors.New("you do not have permission to perform this action")

// Service implements #47's issue-tracking workflow: report, comment, resolve/reopen, list.
type Service struct {
	issues *db.IssueRepository
	media  *db.MediaRepository
	users  *db.UserRepository
	tmdb   *metadata.TMDBClient
}

// NewService builds a Service.
func NewService(issues *db.IssueRepository, media *db.MediaRepository, users *db.UserRepository, tmdb *metadata.TMDBClient) *Service {
	return &Service{issues: issues, media: media, users: users, tmdb: tmdb}
}

// ReportIssue creates a new issue against mediaID, requiring the reporter to hold CreateIssues.
func (s *Service) ReportIssue(ctx context.Context, reporter *db.User, mediaID int64, issueType db.IssueType, problemSeason, problemEpisode int) (*db.Issue, error) {
	if !auth.HasAny(reporter.Permissions, auth.PermissionCreateIssues, auth.PermissionManageIssues) {
		return nil, ErrPermissionDenied
	}
	if _, err := s.media.GetMediaByID(ctx, mediaID); err != nil {
		return nil, fmt.Errorf("looking up media: %w", err)
	}

	issue, err := s.issues.CreateIssue(ctx, issueType, mediaID, reporter.ID, problemSeason, problemEpisode)
	if err != nil {
		return nil, fmt.Errorf("creating issue: %w", err)
	}
	return issue, nil
}

// canView reports whether requester may see issue at all: its own reporter, or anyone holding
// ManageIssues/ViewIssues.
func canView(issue *db.Issue, requester *db.User) bool {
	return issue.CreatedByID == requester.ID || auth.HasAny(requester.Permissions, auth.PermissionManageIssues, auth.PermissionViewIssues)
}

// GetIssue returns issueID if requester may view it. Returns db.ErrIssueNotFound if it doesn't
// exist, or ErrPermissionDenied if the requester may not view it.
func (s *Service) GetIssue(ctx context.Context, requester *db.User, issueID int64) (*db.Issue, error) {
	issue, err := s.issues.GetIssueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	if !canView(issue, requester) {
		return nil, ErrPermissionDenied
	}
	return issue, nil
}

// ListIssues lists every issue requester may see: all of them if they hold ManageIssues/
// ViewIssues, otherwise only their own.
func (s *Service) ListIssues(ctx context.Context, requester *db.User) ([]*db.Issue, error) {
	if auth.HasAny(requester.Permissions, auth.PermissionManageIssues, auth.PermissionViewIssues) {
		return s.issues.ListAllIssues(ctx)
	}
	return s.issues.ListIssuesByUserID(ctx, requester.ID)
}

// AddComment adds a comment to issueID's thread, requiring the commenter be able to view the
// issue (same rule as GetIssue).
func (s *Service) AddComment(ctx context.Context, commenter *db.User, issueID int64, message string) (*db.IssueComment, error) {
	issue, err := s.issues.GetIssueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	if !canView(issue, commenter) {
		return nil, ErrPermissionDenied
	}

	comment, err := s.issues.CreateComment(ctx, issueID, commenter.ID, message)
	if err != nil {
		return nil, fmt.Errorf("adding comment: %w", err)
	}
	return comment, nil
}

// ListComments lists issueID's comment thread, requiring the requester be able to view it.
func (s *Service) ListComments(ctx context.Context, requester *db.User, issueID int64) ([]*db.IssueComment, error) {
	issue, err := s.issues.GetIssueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	if !canView(issue, requester) {
		return nil, ErrPermissionDenied
	}
	return s.issues.ListCommentsByIssueID(ctx, issueID)
}

// ResolveIssue marks issueID resolved. Requires the resolver hold ManageIssues.
func (s *Service) ResolveIssue(ctx context.Context, resolver *db.User, issueID int64) (*db.Issue, error) {
	return s.setStatus(ctx, resolver, issueID, db.IssueStatusResolved)
}

// ReopenIssue marks issueID open again. Requires the reopener hold ManageIssues.
func (s *Service) ReopenIssue(ctx context.Context, reopener *db.User, issueID int64) (*db.Issue, error) {
	return s.setStatus(ctx, reopener, issueID, db.IssueStatusOpen)
}

func (s *Service) setStatus(ctx context.Context, requester *db.User, issueID int64, status db.IssueStatus) (*db.Issue, error) {
	if !auth.HasAny(requester.Permissions, auth.PermissionManageIssues) {
		return nil, ErrPermissionDenied
	}
	updated, err := s.issues.UpdateIssueStatus(ctx, issueID, status, &requester.ID)
	if err != nil {
		return nil, fmt.Errorf("updating issue status: %w", err)
	}
	return updated, nil
}
