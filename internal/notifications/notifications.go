// Package notifications dispatches events (new/approved/declined/available
// requests, plus admin test sends) to whichever notification agents are
// enabled, mirroring upstream's server/lib/notifications package. Each
// agent is a small HTTP (or SMTP) sender; see agents.go.
package notifications

import (
	"context"

	"github.com/Fouchger/Castrarium/internal/applog"
	"github.com/Fouchger/Castrarium/internal/db"
	"github.com/Fouchger/Castrarium/internal/models"
	"github.com/Fouchger/Castrarium/internal/settingsapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Notification type bits, mirrored from upstream's Notification enum
// (server/lib/notifications/index.ts) so saved bitmasks mean the same
// thing. ISSUE_* bits are included for schema/UI parity (the Permissions
// and Notification-type checkboxes already expose them) but are never set
// by this rewrite's dispatcher, since it has no Issues feature yet.
const (
	TypeNone               = 0
	TypeMediaPending       = 2
	TypeMediaApproved      = 4
	TypeMediaAvailable     = 8
	TypeMediaFailed        = 16
	TypeTest               = 32
	TypeMediaDeclined      = 64
	TypeMediaAutoApproved  = 128
	TypeIssueCreated       = 256
	TypeIssueComment       = 512
	TypeIssueResolved      = 1024
	TypeIssueReopened      = 2048
	TypeMediaAutoRequested = 4096
)

// hasType mirrors upstream's hasNotificationType: test notifications always
// pass, regardless of which types an agent/user opted into.
func hasType(enabledTypes, value int) bool {
	if enabledTypes == 0 {
		return true
	}
	if value&TypeTest == 0 {
		value += TypeTest
	}
	return enabledTypes&value != 0
}

// Extra is one "field" of extra context shown in richer agents (Discord
// embeds, etc), mirroring upstream's NotificationPayload.extra entries.
type Extra struct {
	Name  string
	Value string
}

// Payload is the event being dispatched, mirroring the subset of upstream's
// NotificationPayload this rewrite's agents use.
type Payload struct {
	Subject     string
	Message     string
	Image       string
	MediaType   string
	MediaTmdbID int
	RequestID   int
	RequestedBy models.PublicUser
	// NotifyUser, when set, is the single user a per-user agent (Discord/
	// Pushbullet/Pushover/Telegram) should also notify — normally the
	// request's own requester, matching upstream's per-request "also notify
	// the user who asked for it" behavior.
	NotifyUser *models.User
	// NotifyAdmin also sends the event to everyone who can manage requests,
	// by their email address and their own agent settings.
	NotifyAdmin bool
	Extra       []Extra
	// NotifType is set by Notify (or, for test sends, by the test handler)
	// so the Webhook agent's {{notification_type}}/{{event}} template
	// variables can report which event is being sent.
	NotifType int
}

// notificationTypeNames mirrors the Notification enum names in
// web/shared-server/lib/notifications/index.ts, for the Webhook agent's
// {{notification_type}} and {{event}} template variables.
var notificationTypeNames = map[int]string{
	TypeMediaPending:       "MEDIA_PENDING",
	TypeMediaApproved:      "MEDIA_APPROVED",
	TypeMediaAvailable:     "MEDIA_AVAILABLE",
	TypeMediaFailed:        "MEDIA_FAILED",
	TypeTest:               "TEST_NOTIFICATION",
	TypeMediaDeclined:      "MEDIA_DECLINED",
	TypeMediaAutoApproved:  "MEDIA_AUTO_APPROVED",
	TypeIssueCreated:       "ISSUE_CREATED",
	TypeIssueComment:       "ISSUE_COMMENT",
	TypeIssueResolved:      "ISSUE_RESOLVED",
	TypeIssueReopened:      "ISSUE_REOPENED",
	TypeMediaAutoRequested: "MEDIA_AUTO_REQUESTED",
}

// NotificationTypeName returns the enum name for a single notification-type
// bit, or "" if it isn't one of the known bits.
func NotificationTypeName(notifType int) string {
	return notificationTypeNames[notifType]
}

// Notify sends an event to every enabled admin notification agent whose
// Types bitmask includes notifType, and — for Discord/Pushbullet/Pushover/
// Telegram — to payload.NotifyUser's own personal agent settings too, when
// that user opted into notifType. Errors are logged, not returned: a
// misconfigured notification agent should never fail the request/approval
// action that triggered it.
func Notify(ctx context.Context, pool *pgxpool.Pool, notifType int, payload Payload) {
	defer func() {
		if r := recover(); r != nil {
			applog.Errorf("Notifications", "recovered from panic: %v", r)
		}
	}()

	settings, err := settingsapi.Get(ctx, pool)
	if err != nil {
		applog.Warnf("Notifications", "unable to load settings: %v", err)
		return
	}
	n := settings.Notifications
	payload.NotifType = notifType

	if n.Discord.Enabled && hasType(n.Discord.Types, notifType) {
		dispatch("discord", func() error { return sendDiscord(n.Discord, payload) })
	}
	if n.Slack.Enabled && hasType(n.Slack.Types, notifType) {
		dispatch("slack", func() error { return sendSlack(n.Slack, payload) })
	}
	if n.Telegram.Enabled && hasType(n.Telegram.Types, notifType) {
		dispatch("telegram", func() error {
			return sendTelegram(n.Telegram, n.Telegram.ChatID, n.Telegram.MessageThreadID, n.Telegram.SendSilently, payload)
		})
	}
	if n.Pushbullet.Enabled && hasType(n.Pushbullet.Types, notifType) {
		dispatch("pushbullet", func() error { return sendPushbullet(n.Pushbullet, payload) })
	}
	if n.Pushover.Enabled && hasType(n.Pushover.Types, notifType) {
		dispatch("pushover", func() error {
			return sendPushover(n.Pushover, n.Pushover.AccessToken, n.Pushover.UserToken, n.Pushover.Sound, payload)
		})
	}
	if n.Webhook.Enabled && hasType(n.Webhook.Types, notifType) {
		dispatch("webhook", func() error { return sendWebhook(n.Webhook, payload) })
	}
	if n.Gotify.Enabled && hasType(n.Gotify.Types, notifType) {
		dispatch("gotify", func() error { return sendGotify(n.Gotify, payload) })
	}
	if n.Ntfy.Enabled && hasType(n.Ntfy.Types, notifType) {
		dispatch("ntfy", func() error { return sendNtfy(n.Ntfy, payload) })
	}
	if n.Email.Enabled && hasType(n.Email.Types, notifType) && userWantsEmail(ctx, pool, notifType, payload.NotifyUser) {
		dispatch("email", func() error { return sendEmail(n.Email, payload) })
	}

	if payload.NotifyUser != nil {
		notifyUserPersonalAgents(ctx, pool, notifType, n, *payload.NotifyUser, payload)
	}
	if payload.NotifyAdmin {
		notifyAdmins(ctx, pool, notifType, n, payload)
	}
}

// notifyAdmins mirrors the notifyAdmin branch of upstream's agents and its
// shouldSendAdminNotification (server/lib/notifications, seerr-team/seerr
// 3592e19).
func notifyAdmins(ctx context.Context, pool *pgxpool.Pool, notifType int, n settingsapi.NotificationsSettings, payload Payload) {
	users, _, err := db.ListUsers(ctx, pool, "", "", "", 0, 0)
	if err != nil {
		applog.Warnf("Notifications", "unable to list users: %v", err)
		return
	}
	var discordIDs []string
	for _, user := range users {
		if !user.HasPermission(models.PermissionManageRequests) ||
			(payload.NotifyUser != nil && user.ID == payload.NotifyUser.ID) ||
			(notifType == TypeMediaAutoApproved && user.ID == payload.RequestedBy.ID) {
			continue
		}
		us, err := db.GetUserNotificationSettings(ctx, pool, user.ID)
		if err != nil {
			applog.Warnf("Notifications", "unable to load user %d settings: %v", user.ID, err)
			continue
		}
		// Email is the one agent a user gets without having chosen it.
		types, chosen := us.NotificationTypes["email"]
		if n.Email.Enabled && hasType(n.Email.Types, notifType) && (!chosen || types&notifType != 0) {
			own := payload
			own.NotifyUser = &user
			dispatch("email (admin)", func() error { return sendEmail(n.Email, own) })
		}
		for _, agent := range adminAgents(n, us, notifType) {
			switch agent {
			case "discord":
				discordIDs = append(discordIDs, us.DiscordIDs...)
			case "pushbullet":
				dispatch("pushbullet (admin)", func() error {
					return sendPushbullet(settingsapi.NotificationPushbullet{Enabled: true, AccessToken: us.PushbulletAccessToken}, payload)
				})
			case "pushover":
				dispatch("pushover (admin)", func() error {
					return sendPushover(n.Pushover, us.PushoverApplicationToken, us.PushoverUserKey, us.PushoverSound, payload)
				})
			case "telegram":
				dispatch("telegram (admin)", func() error {
					return sendTelegram(n.Telegram, us.TelegramChatID, us.TelegramMessageThreadID, us.TelegramSendSilently, payload)
				})
			}
		}
	}
	if len(discordIDs) > 0 {
		dispatch("discord (admin)", func() error { return sendDiscordMentions(n.Discord, discordIDs, payload) })
	}
}

// adminAgents names the personal agents which tell an approver about an event:
// those they ticked it for, unless the system agent already sends to the same
// place.
func adminAgents(n settingsapi.NotificationsSettings, us db.UserNotificationSettings, notifType int) []string {
	ticked := func(agent string) bool { return us.NotificationTypes[agent]&notifType != 0 }
	var agents []string
	if n.Discord.Enabled && n.Discord.EnableMentions && len(us.DiscordIDs) > 0 && ticked("discord") {
		agents = append(agents, "discord")
	}
	if n.Pushbullet.Enabled && ticked("pushbullet") && us.PushbulletAccessToken != "" &&
		us.PushbulletAccessToken != n.Pushbullet.AccessToken {
		agents = append(agents, "pushbullet")
	}
	if n.Pushover.Enabled && ticked("pushover") && us.PushoverApplicationToken != "" && us.PushoverUserKey != "" &&
		us.PushoverApplicationToken != n.Pushover.AccessToken && us.PushoverUserKey != n.Pushover.UserToken {
		agents = append(agents, "pushover")
	}
	if n.Telegram.Enabled && ticked("telegram") && us.TelegramChatID != "" && us.TelegramChatID != n.Telegram.ChatID {
		agents = append(agents, "telegram")
	}
	return agents
}

// userWantsEmail applies the recipient's own Email tab choices. Someone who
// never saved that tab gets every type, as upstream does.
func userWantsEmail(ctx context.Context, pool *pgxpool.Pool, notifType int, user *models.User) bool {
	if user == nil || user.ID == 0 {
		return true
	}
	us, err := db.GetUserNotificationSettings(ctx, pool, user.ID)
	if err != nil {
		return true
	}
	types, chosen := us.NotificationTypes["email"]
	return !chosen || hasType(types, notifType)
}

func notifyUserPersonalAgents(ctx context.Context, pool *pgxpool.Pool, notifType int, n settingsapi.NotificationsSettings, user models.User, payload Payload) {
	us, err := db.GetUserNotificationSettings(ctx, pool, user.ID)
	if err != nil {
		applog.Warnf("Notifications", "unable to load user %d settings: %v", user.ID, err)
		return
	}

	if n.Discord.Enabled && n.Discord.EnableMentions && len(us.DiscordIDs) > 0 && hasType(us.NotificationTypes["discord"], notifType) {
		dispatch("discord (user)", func() error { return sendDiscordMentions(n.Discord, us.DiscordIDs, payload) })
	}
	if n.Pushbullet.Enabled && us.PushbulletAccessToken != "" && hasType(us.NotificationTypes["pushbullet"], notifType) {
		dispatch("pushbullet (user)", func() error {
			return sendPushbullet(settingsapi.NotificationPushbullet{
				Enabled:     true,
				AccessToken: us.PushbulletAccessToken,
			}, payload)
		})
	}
	if n.Pushover.Enabled && us.PushoverApplicationToken != "" && us.PushoverUserKey != "" && hasType(us.NotificationTypes["pushover"], notifType) {
		dispatch("pushover (user)", func() error {
			return sendPushover(n.Pushover, us.PushoverApplicationToken, us.PushoverUserKey, us.PushoverSound, payload)
		})
	}
	if n.Telegram.Enabled && us.TelegramChatID != "" && hasType(us.NotificationTypes["telegram"], notifType) {
		dispatch("telegram (user)", func() error {
			return sendTelegram(n.Telegram, us.TelegramChatID, us.TelegramMessageThreadID, us.TelegramSendSilently, payload)
		})
	}
}

// dispatch runs one agent's send in the background, so a slow or unreachable
// service never holds up the caller.
func dispatch(agent string, send func() error) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				applog.Errorf("Notifications", "%s: recovered from panic: %v", agent, r)
			}
		}()
		logErr(agent, send())
	}()
}

func logErr(agent string, err error) {
	if err != nil {
		applog.Errorf("Notifications", "%s send failed: %v", agent, err)
	}
}
