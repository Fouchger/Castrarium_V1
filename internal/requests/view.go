package requests

import (
	"context"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/metadata"
)

// UserSummary is just enough about a user for a request list UI (#91) to show who requested or
// approved/declined something -- never permissions, tokens, or a password hash.
type UserSummary struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"displayName"`
}

func userSummary(u *db.User) UserSummary {
	name := u.Email
	if u.Username != nil && *u.Username != "" {
		name = *u.Username
	}
	return UserSummary{ID: u.ID, DisplayName: name}
}

// RequestView is one request enriched with its underlying title/poster (the same shape
// discover/search already return, so the frontend's existing card rendering applies unchanged)
// and the requester/approver's display name -- #91's list UI needs both without a fan-out of its
// own per-row API calls.
type RequestView struct {
	*db.MediaRequest
	Media       metadata.SearchResult `json:"media"`
	RequestedBy UserSummary           `json:"requestedBy"`
	ModifiedBy  *UserSummary          `json:"modifiedBy,omitempty"`
}

// ViewRequests enriches reqs for #91's list UI: one TMDB call per unique underlying title (not
// per request -- e.g. several season requests against the same show share one call) and one
// batch user lookup for the whole list (not one per row).
func (s *Service) ViewRequests(ctx context.Context, reqs []*db.MediaRequest) ([]*RequestView, error) {
	users, err := s.loadRequestUsers(ctx, reqs)
	if err != nil {
		return nil, err
	}

	type mediaKey struct {
		mediaType db.MediaType
		tmdbID    int64
	}
	mediaCache := map[mediaKey]metadata.SearchResult{}

	views := make([]*RequestView, 0, len(reqs))
	for _, req := range reqs {
		m, err := s.media.GetMediaByID(ctx, req.MediaID)
		if err != nil {
			return nil, fmt.Errorf("looking up media for request %d: %w", req.ID, err)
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
				// One title's TMDB lookup failing (removed from TMDB, a transient rate limit,
				// etc.) must not take the whole admin queue down for every request in it --
				// fall back to an empty title/poster for just this row rather than erroring the
				// entire response. The frontend already has to handle a result with no
				// posterPath (#89's placeholder card), so this degrades the same way.
				result = metadata.SearchResult{ID: int(m.TMDBID), MediaType: metadata.MediaType(m.MediaType)}
			} else {
				result = *fetched
			}
			mediaCache[key] = result
		}

		view := &RequestView{MediaRequest: req, Media: result, RequestedBy: users[req.RequestedByID]}
		if req.ModifiedByID != nil {
			if modifier, ok := users[*req.ModifiedByID]; ok {
				view.ModifiedBy = &modifier
			}
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *Service) loadRequestUsers(ctx context.Context, reqs []*db.MediaRequest) (map[int64]UserSummary, error) {
	idSet := make(map[int64]struct{}, len(reqs))
	for _, req := range reqs {
		idSet[req.RequestedByID] = struct{}{}
		if req.ModifiedByID != nil {
			idSet[*req.ModifiedByID] = struct{}{}
		}
	}
	ids := make([]int64, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}

	rows, err := s.users.GetByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("looking up requesters: %w", err)
	}
	summaries := make(map[int64]UserSummary, len(rows))
	for _, u := range rows {
		summaries[u.ID] = userSummary(u)
	}
	return summaries, nil
}
