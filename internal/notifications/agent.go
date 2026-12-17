// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file
// server/lib/notifications/index.ts's Notification enum and NotificationPayload shape, commit
// a60e1da63d94d28c417141ce49eeb25faaaf4b5a. Originally licensed under MIT.
// Ported/modified on 2026-12-15. See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: only the event types #44 (requests) and #47 (issues) actually produce are
// ported (upstream also has MEDIA_FAILED and MEDIA_AUTO_REQUESTED, for features not built yet).
// Extra is a flat string map here, not upstream's ordered name/value list -- Go's map has no
// ordering guarantee, acceptable for the simple key/value pairs this carries (e.g. "Requested
// Seasons"). TEST_NOTIFICATION is kept, for a future "send test notification" admin action.
package notifications

import "context"

// Event is the kind of thing that happened, used by agents to decide what to say (and, once
// per-event filtering exists, whether to say it at all -- out of scope for this pass, see
// manager.go's doc comment).
type Event string

const (
	EventMediaPending      Event = "media_pending"
	EventMediaApproved     Event = "media_approved"
	EventMediaAutoApproved Event = "media_auto_approved"
	EventMediaDeclined     Event = "media_declined"
	EventMediaAvailable    Event = "media_available"
	EventIssueCreated      Event = "issue_created"
	EventIssueCommented    Event = "issue_commented"
	EventIssueResolved     Event = "issue_resolved"
	EventIssueReopened     Event = "issue_reopened"
	EventTest              Event = "test_notification"
	// The following are indexer-domain events (#197/#231) -- Prowlarr's own Settings >
	// Notifications page has equivalents (on grab, on health issue, on indexer add/update/
	// delete/test, on app-sync failure, on indexer definition update available), confirmed live
	// against a real Prowlarr instance per #197's own issue body; these are original Castrarium
	// names for the same concepts, not ported Prowlarr identifiers. Nothing fires these yet --
	// that's #189 (indexer CRUD)/#195 (Apps sync)/#190 (bulk toolbar)'s job, each a separate,
	// already-tracked dependency of #197.
	EventIndexerGrab             Event = "indexer_grab"
	EventIndexerHealthIssue      Event = "indexer_health_issue"
	EventIndexerAdded            Event = "indexer_added"
	EventIndexerUpdated          Event = "indexer_updated"
	EventIndexerDeleted          Event = "indexer_deleted"
	EventIndexerTested           Event = "indexer_tested"
	EventAppSyncFailed           Event = "app_sync_failed"
	EventIndexerDefinitionUpdate Event = "indexer_definition_update"
)

// Notification is one event to announce -- already rendered into plain text/fields by the
// caller (internal/requests, internal/issues), not a raw domain object each agent would have to
// know how to format. Keeping agents dumb-but-simple is a deliberate choice: upstream's agents
// each independently reach into i18n, user settings, and the Media/MediaRequest/Issue entities
// themselves; this keeps the rendering logic in one place.
type Notification struct {
	Event   Event
	Subject string
	Message string
	// Image is an optional poster/thumbnail URL.
	Image string
	// URL, if set, links back to the relevant title/issue in Castrarium's own UI (once one
	// exists) -- empty for now since there's nothing to link to yet.
	URL string
	// Extra carries small supplementary key/value pairs (e.g. "Requested Seasons": "1, 2").
	Extra map[string]string
}

// Agent sends one Notification through a single configured provider (Discord, Slack, etc.).
type Agent interface {
	Send(ctx context.Context, n Notification) error
}
