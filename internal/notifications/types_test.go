package notifications

import (
	"context"
	"slices"
	"testing"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
)

func TestHasType(t *testing.T) {
	for _, c := range []struct {
		ticked, sent int
		want         bool
	}{
		{0, TypeMediaPending, false},
		{TypeMediaPending, TypeMediaPending, true},
		{TypeMediaApproved, TypeMediaPending, false},
		// The test bit, which "tick all" sets, does not stand for every type.
		{TypeTest | TypeMediaApproved, TypeMediaPending, false},
		// A test send is never filtered.
		{0, TypeTest, true},
	} {
		if got := hasType(c.ticked, c.sent); got != c.want {
			t.Errorf("hasType(%d, %d) = %v", c.ticked, c.sent, got)
		}
	}
}

// As upstream: the system email agent has no types of its own, and someone who
// never saved their choices gets email and nothing else.
func TestNeverSavedChoices(t *testing.T) {
	pool := testDB(t)
	ctx := context.Background()
	host, port, recipients := fakeSMTP(t)
	if _, err := settingsapi.Update(ctx, pool, func(m *settingsapi.Main) {
		m.Notifications.Email = settingsapi.NotificationEmail{
			Enabled: true, SmtpHost: host, SmtpPort: port, IgnoreTLS: true, EmailFrom: "from@x.test",
		}
	}); err != nil {
		t.Fatal(err)
	}
	user, err := db.CreateUser(ctx, pool, models.User{Email: "u@x.test", Username: "u", UserType: 1})
	if err != nil {
		t.Fatal(err)
	}

	us, err := db.GetUserNotificationSettings(ctx, pool, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasType(us.NotificationTypes["email"], TypeMediaApproved) || us.NotificationTypes["telegram"] != 0 {
		t.Fatalf("never saved: %v", us.NotificationTypes)
	}
	Notify(ctx, pool, TypeMediaApproved, Payload{Subject: "s", NotifyUser: &user})
	if got := received(recipients); !slices.Equal(got, []string{"u@x.test"}) {
		t.Fatalf("approval went to %v", got)
	}

	// Unticking everything stops it.
	us.NotificationTypes["email"] = 0
	if err := db.UpdateUserNotificationSettings(ctx, pool, user.ID, us); err != nil {
		t.Fatal(err)
	}
	Notify(ctx, pool, TypeMediaApproved, Payload{Subject: "s", NotifyUser: &user})
	if got := received(recipients); len(got) != 0 {
		t.Fatalf("approval went to %v", got)
	}
}
