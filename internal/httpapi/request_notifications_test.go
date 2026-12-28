package httpapi

import (
	"testing"

	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/notifications"
)

// As upstream: approvers hear about new requests, the requester about the
// answer.
func TestRequestNotificationRecipients(t *testing.T) {
	requester := models.PublicUser{ID: 7, Email: "r@x.test"}
	for notifType, admin := range map[int]bool{
		notifications.TypeMediaPending:      true,
		notifications.TypeMediaAutoApproved: true,
		notifications.TypeMediaFailed:       true,
		notifications.TypeMediaApproved:     false,
		notifications.TypeMediaDeclined:     false,
	} {
		notifyAdmin, user := requestRecipients(notifType, requester)
		if notifyAdmin != admin || (user == nil) != admin || (user != nil && user.ID != requester.ID) {
			t.Errorf("%s: admin %v, user %v", notifications.NotificationTypeName(notifType), notifyAdmin, user)
		}
	}
}
