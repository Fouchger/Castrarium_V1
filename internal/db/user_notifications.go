package db

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

// UserNotificationSettings mirrors the subset of upstream's UserSettings
// entity that backs the per-user Notifications settings tab (Discord,
// Pushbullet, Pushover, Telegram access details and per-agent notification
// type bitmasks). Kept out of the main User/scanUser path since most
// queries never need it.
type UserNotificationSettings struct {
	DiscordIDs                []string       `json:"discordIds"`
	PushbulletAccessToken     string         `json:"pushbulletAccessToken"`
	PushoverApplicationToken  string         `json:"pushoverApplicationToken"`
	PushoverUserKey           string         `json:"pushoverUserKey"`
	PushoverSound             string         `json:"pushoverSound"`
	TelegramChatID            string         `json:"telegramChatId"`
	TelegramMessageThreadID   string         `json:"telegramMessageThreadId"`
	TelegramSendSilently      bool           `json:"telegramSendSilently"`
	NotificationTypes         map[string]int `json:"notificationTypes"`
}

// allNotificationTypes is every type bit of notifications.Type*, as upstream's
// ALL_NOTIFICATIONS.
const allNotificationTypes = 8190

func GetUserNotificationSettings(ctx context.Context, pool *pgxpool.Pool, userID int) (UserNotificationSettings, error) {
	var s UserNotificationSettings
	var discordIDs, notificationTypes []byte
	err := pool.QueryRow(ctx, `
		SELECT discord_ids, pushbullet_access_token, pushover_application_token,
			pushover_user_key, pushover_sound, telegram_chat_id,
			telegram_message_thread_id, telegram_send_silently, notification_types
		FROM "user" WHERE id = $1`, userID,
	).Scan(
		&discordIDs, &s.PushbulletAccessToken, &s.PushoverApplicationToken,
		&s.PushoverUserKey, &s.PushoverSound, &s.TelegramChatID,
		&s.TelegramMessageThreadID, &s.TelegramSendSilently, &notificationTypes,
	)
	if err != nil {
		return UserNotificationSettings{}, err
	}
	if err := json.Unmarshal(discordIDs, &s.DiscordIDs); err != nil {
		return UserNotificationSettings{}, err
	}
	if err := json.Unmarshal(notificationTypes, &s.NotificationTypes); err != nil {
		return UserNotificationSettings{}, err
	}
	if s.DiscordIDs == nil {
		s.DiscordIDs = []string{}
	}
	if s.NotificationTypes == nil {
		s.NotificationTypes = map[string]int{}
	}
	// As upstream's UserSettings: email and web push are on until the user
	// chooses otherwise, the other agents off.
	for _, agent := range []string{"email", "webpush"} {
		if _, saved := s.NotificationTypes[agent]; !saved {
			s.NotificationTypes[agent] = allNotificationTypes
		}
	}
	return s, nil
}

func UpdateUserNotificationSettings(ctx context.Context, pool *pgxpool.Pool, userID int, s UserNotificationSettings) error {
	discordIDs, err := json.Marshal(s.DiscordIDs)
	if err != nil {
		return err
	}
	notificationTypes, err := json.Marshal(s.NotificationTypes)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		UPDATE "user" SET
			discord_ids = $2, pushbullet_access_token = $3, pushover_application_token = $4,
			pushover_user_key = $5, pushover_sound = $6, telegram_chat_id = $7,
			telegram_message_thread_id = $8, telegram_send_silently = $9, notification_types = $10,
			updated_at = now()
		WHERE id = $1`,
		userID, discordIDs, s.PushbulletAccessToken, s.PushoverApplicationToken,
		s.PushoverUserKey, s.PushoverSound, s.TelegramChatID,
		s.TelegramMessageThreadID, s.TelegramSendSilently, notificationTypes,
	)
	return err
}
