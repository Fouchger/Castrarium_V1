package notifications

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testDB gives the test its own database, because packages run in parallel.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := db.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	const name = "notify_test"
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// fakeSMTP accepts mail and reports each recipient.
func fakeSMTP(t *testing.T) (string, int, chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	recipients := make(chan string, 16)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				in := bufio.NewReader(conn)
				fmt.Fprint(conn, "220 ready\r\n")
				data := false
				for {
					line, err := in.ReadString('\n')
					if err != nil {
						return
					}
					switch {
					case data:
						if line == ".\r\n" {
							data = false
							fmt.Fprint(conn, "250 ok\r\n")
						}
					case strings.HasPrefix(line, "RCPT TO:"):
						recipients <- strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "RCPT TO:")), "<>")
						fmt.Fprint(conn, "250 ok\r\n")
					case strings.HasPrefix(line, "DATA"):
						data = true
						fmt.Fprint(conn, "354 go\r\n")
					case strings.HasPrefix(line, "QUIT"):
						fmt.Fprint(conn, "221 bye\r\n")
						return
					default:
						fmt.Fprint(conn, "250 ok\r\n")
					}
				}
			}()
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	number, _ := strconv.Atoi(port)
	return host, number, recipients
}

func received(recipients chan string) []string {
	var got []string
	for {
		select {
		case to := <-recipients:
			got = append(got, to)
		case <-time.After(500 * time.Millisecond):
			slices.Sort(got)
			return got
		}
	}
}

// A pending request reaches the people who can approve it, and nobody else.
func TestAdminEmailRecipients(t *testing.T) {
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

	user := func(email string, permissions int) models.User {
		u, err := db.CreateUser(ctx, pool, models.User{Email: email, Username: email, UserType: 1, Permissions: permissions})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin := user("admin@x.test", models.PermissionAdmin)
	user("manager@x.test", models.PermissionManageRequests)
	requester := user("requester@x.test", models.PermissionRequest)
	optedOut := user("optedout@x.test", models.PermissionManageRequests)
	if err := db.UpdateUserNotificationSettings(ctx, pool, optedOut.ID, db.UserNotificationSettings{
		DiscordIDs: []string{}, NotificationTypes: map[string]int{"email": TypeMediaAvailable},
	}); err != nil {
		t.Fatal(err)
	}

	event := Payload{
		Subject: "Film requires approval", Message: "m", NotifyAdmin: true,
		RequestedBy: models.PublicUser{ID: requester.ID},
	}
	Notify(ctx, pool, TypeMediaPending, event)
	if got := received(recipients); !slices.Equal(got, []string{"admin@x.test", "manager@x.test"}) {
		t.Fatalf("pending request went to %v", got)
	}

	// Whoever made the request is not told it was approved automatically.
	event.RequestedBy = models.PublicUser{ID: admin.ID}
	Notify(ctx, pool, TypeMediaAutoApproved, event)
	if got := received(recipients); !slices.Equal(got, []string{"manager@x.test"}) {
		t.Fatalf("automatic approval went to %v", got)
	}

	// An event for the requester goes to them alone.
	Notify(ctx, pool, TypeMediaApproved, Payload{Subject: "s", NotifyUser: &requester})
	if got := received(recipients); !slices.Equal(got, []string{"requester@x.test"}) {
		t.Fatalf("approval went to %v", got)
	}
}

// Personal agents reach an approver only if they ticked the type, and never
// repeat what the system agent already sends to the same place.
func TestAdminPersonalAgents(t *testing.T) {
	n := settingsapi.NotificationsSettings{}
	n.Telegram.Enabled, n.Telegram.ChatID = true, "system-chat"
	n.Pushover.Enabled, n.Pushover.AccessToken, n.Pushover.UserToken = true, "system-app", "system-user"
	n.Pushbullet.Enabled, n.Pushbullet.AccessToken = true, "system-token"

	us := db.UserNotificationSettings{
		TelegramChatID: "mine", PushoverApplicationToken: "app", PushoverUserKey: "key", PushbulletAccessToken: "token",
	}
	if got := adminAgents(n, us, TypeMediaPending); len(got) != 0 {
		t.Fatalf("nothing was ticked, got %v", got)
	}

	us.NotificationTypes = map[string]int{"telegram": TypeMediaPending, "pushover": TypeMediaPending, "pushbullet": TypeMediaPending}
	if got := adminAgents(n, us, TypeMediaPending); !slices.Equal(got, []string{"pushbullet", "pushover", "telegram"}) {
		t.Fatalf("got %v", got)
	}

	us.TelegramChatID, us.PushoverUserKey, us.PushbulletAccessToken = "system-chat", "system-user", "system-token"
	if got := adminAgents(n, us, TypeMediaPending); len(got) != 0 {
		t.Fatalf("already sent by the system agents, got %v", got)
	}
}
