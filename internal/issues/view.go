package issues

import (
	"context"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

// UserSummary is just enough about a user for an issue list/detail UI (#93) to show who reported
// or resolved/reopened something, or who left a comment -- never permissions, tokens, or a
// password hash. Same shape as requests.UserSummary; kept separate rather than shared across
// packages for now, matching this codebase's existing posture of one small, self-contained view
// type per domain rather than a premature cross-domain abstraction.
// AvatarURL (#336) is nil for a local account; the frontend falls back to generated initials.
type UserSummary struct {
	ID          int64   `json:"id"`
	DisplayName string  `json:"displayName"`
	AvatarURL   *string `json:"avatarUrl,omitempty"`
}

func userSummary(u *db.User) UserSummary {
	name := u.Email
	if u.Username != nil && *u.Username != "" {
		name = *u.Username
	}
	return UserSummary{ID: u.ID, DisplayName: name, AvatarURL: u.AvatarURL}
}

// IssueView is one issue enriched with its underlying title/poster (the same shape discover/
// search already return) and the reporter/resolver's display name -- #93's list/detail UI needs
// both without a fan-out of its own per-row API calls.
type IssueView struct {
	*db.Issue
	Media      metadata.SearchResult `json:"media"`
	ReportedBy UserSummary           `json:"reportedBy"`
	ModifiedBy *UserSummary          `json:"modifiedBy,omitempty"`
}

// CommentView is one comment enriched with its author's display name.
type CommentView struct {
	*db.IssueComment
	User UserSummary `json:"user"`
}

// ViewIssues enriches list for #93's list/detail UI: one TMDB call per unique underlying title
// (not per issue) and one batch user lookup for the whole list (not one per row). Mirrors
// requests.Service.ViewRequests's own approach and its resilience posture: one title's TMDB
// lookup failing must not take the whole list down, so it falls back to an empty title/poster
// for just that row.
func (s *Service) ViewIssues(ctx context.Context, list []*db.Issue) ([]*IssueView, error) {
	userIDs := make(map[int64]struct{}, len(list)*2)
	for _, issue := range list {
		userIDs[issue.CreatedByID] = struct{}{}
		if issue.ModifiedByID != nil {
			userIDs[*issue.ModifiedByID] = struct{}{}
		}
	}
	users, err := s.loadUsers(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	type mediaKey struct {
		mediaType db.MediaType
		tmdbID    int64
	}
	mediaCache := map[mediaKey]metadata.SearchResult{}

	views := make([]*IssueView, 0, len(list))
	for _, issue := range list {
		m, err := s.media.GetMediaByID(ctx, issue.MediaID)
		if err != nil {
			return nil, fmt.Errorf("looking up media for issue %d: %w", issue.ID, err)
		}

		key := mediaKey{mediaType: m.MediaType, tmdbID: m.TMDBID}
		result, ok := mediaCache[key]
		if !ok {
			var fetched *metadata.SearchResult
			if m.MediaType == db.MediaTypeMovie {
				fetched, err = s.tmdb.GetMovie(ctx, int(m.TMDBID), "")
			} else {
				fetched, err = s.tmdb.GetTVShow(ctx, int(m.TMDBID), "")
			}
			if err != nil {
				result = metadata.SearchResult{ID: int(m.TMDBID), MediaType: metadata.MediaType(m.MediaType)}
			} else {
				result = *fetched
			}
			mediaCache[key] = result
		}

		view := &IssueView{Issue: issue, Media: result, ReportedBy: users[issue.CreatedByID]}
		if issue.ModifiedByID != nil {
			if modifier, ok := users[*issue.ModifiedByID]; ok {
				view.ModifiedBy = &modifier
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// ViewComments enriches comments with each author's display name, in one batch user lookup.
func (s *Service) ViewComments(ctx context.Context, comments []*db.IssueComment) ([]*CommentView, error) {
	userIDs := make(map[int64]struct{}, len(comments))
	for _, c := range comments {
		userIDs[c.UserID] = struct{}{}
	}
	users, err := s.loadUsers(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	views := make([]*CommentView, 0, len(comments))
	for _, c := range comments {
		views = append(views, &CommentView{IssueComment: c, User: users[c.UserID]})
	}
	return views, nil
}

func (s *Service) loadUsers(ctx context.Context, idSet map[int64]struct{}) (map[int64]UserSummary, error) {
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	rows, err := s.users.GetByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("looking up users: %w", err)
	}
	summaries := make(map[int64]UserSummary, len(rows))
	for _, u := range rows {
		summaries[u.ID] = userSummary(u)
	}
	return summaries, nil
}
