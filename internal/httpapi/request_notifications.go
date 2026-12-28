package httpapi

import (
	"context"
	"fmt"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/notifications"
	"github.com/Fouchger/Castrarium/internal/tmdb"
)

// tmdbPosterURL builds a full poster image URL from TMDB's own CDN (not
// proxied through this app), since notification agents (Discord embeds,
// webhook payloads) need an absolute URL they can fetch themselves.
func tmdbPosterURL(path string) string {
	if path == "" {
		return ""
	}
	return "https://image.tmdb.org/t/p/w600_and_h900_bestv2" + path
}

// requestRecipients mirrors upstream's MediaRequest.sendNotification: an answer
// to a request goes to whoever asked, everything else to the approvers.
func requestRecipients(notifType int, requester models.PublicUser) (notifyAdmin bool, notifyUser *models.User) {
	switch notifType {
	case notifications.TypeMediaApproved, notifications.TypeMediaDeclined:
		return false, &models.User{ID: requester.ID, Email: requester.Email}
	}
	return true, nil
}

// notifyMediaRequest dispatches a request lifecycle event (new/approved/
// declined) in the background: it looks up the title/poster from TMDB so
// the notification reads like upstream's (e.g. "Breaking Bad" rather than
// "tv #1396"), then calls notifications.Notify. Run via `go`, since a slow
// or unreachable notification agent must never delay the request/approval
// response.
func (s *Server) notifyMediaRequest(notifType int, req models.MediaRequest, subjectVerb string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				applog.Errorf("Notifications", "notifyMediaRequest: recovered from panic: %v", r)
			}
		}()

		title := fmt.Sprintf("%s #%d", req.MediaType, req.Media.TmdbID)
		var image string
		if req.MediaType == "movie" {
			if d, err := tmdb.GetMovieDetails(req.Media.TmdbID); err == nil {
				title = d.Title
				image = tmdbPosterURL(d.PosterPath)
			}
		} else {
			if d, err := tmdb.GetTvDetails(req.Media.TmdbID); err == nil {
				title = d.Name
				image = tmdbPosterURL(d.PosterPath)
			}
		}

		notifyAdmin, notifyUser := requestRecipients(notifType, req.RequestedBy)
		notifications.Notify(context.Background(), s.DB, notifType, notifications.Payload{
			Subject:     fmt.Sprintf("%s %s", title, subjectVerb),
			Message:     fmt.Sprintf("%s was requested by %s.", title, req.RequestedBy.DisplayName),
			Image:       image,
			MediaType:   req.MediaType,
			MediaTmdbID: req.Media.TmdbID,
			RequestID:   req.ID,
			RequestedBy: req.RequestedBy,
			NotifyAdmin: notifyAdmin,
			NotifyUser:  notifyUser,
			Extra: []notifications.Extra{
				{Name: "Requested By", Value: req.RequestedBy.DisplayName},
			},
		})
	}()
}
