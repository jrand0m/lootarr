// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "time"

// EventType names a domain event: `<entity>.<verb>`, past tense, media kind
// as a field.
type EventType string

const (
	EvItemAdded         EventType = "item.added"
	EvItemUpdated       EventType = "item.updated"
	EvItemDeleted       EventType = "item.deleted"
	EvItemAvailable     EventType = "item.available"
	EvSearchCompleted   EventType = "search.completed"
	EvGrabSent          EventType = "grab.sent"
	EvGrabFailed        EventType = "grab.failed"
	EvDecisionShadowed  EventType = "decision.shadowed"
	EvClientShadowed    EventType = "downloader.shadowed" // a downloader write recorded, not sent (shadow mode)
	EvDownloadProgress  EventType = "download.progress"
	EvDownloadState     EventType = "download.state_changed"
	EvDownloadCompleted EventType = "download.completed"
	EvDownloadFailed    EventType = "download.failed"
	EvDownloadRemoved   EventType = "download.removed"
	EvDownloadAssigned  EventType = "download.assigned" // the user re-filed a download under a media kind and linked it to library items
	EvImportCompleted   EventType = "import.completed"
	EvImportBlocked     EventType = "import.blocked"
	EvImportFailed      EventType = "import.failed"
	EvPayloadRejected   EventType = "payload.rejected"
	EvFileRenamed       EventType = "file.renamed"
	EvFileDeleted       EventType = "file.deleted"
	EvBlocklistAdded    EventType = "blocklist.added"
	EvBlocklistRemoved  EventType = "blocklist.removed"
	EvRuleActed         EventType = "rule.acted"
	EvRuleRunCompleted  EventType = "rule.run_completed"
	EvRuleUndone        EventType = "rule.undone"
	EvHealthChanged     EventType = "health.changed"
	EvRefreshAbandoned  EventType = "refresh.abandoned" // a media-server refresh gave up after its retries
	EvConfigApplied     EventType = "config.applied"
	EvConfigApplyFailed EventType = "config.apply_failed"
	EvConfigDrifted     EventType = "config.drifted"
	EvMediaKindMode     EventType = "mediakind.mode_changed"
	EvPluginLoaded      EventType = "plugin.loaded"
	EvPluginChanged     EventType = "plugin.changed" // a module was installed, updated, rolled back or uninstalled (audit)
	EvJobUpdated        EventType = "job.updated"
	EvCommandUpdated    EventType = "command.updated"
	EvMigrationProgress EventType = "migration.progress"
	EvMigrationComplete EventType = "migration.run_completed"
	EvMCPCalled         EventType = "mcp.called"      // an assistant called a tool over MCP (audit)
	EvQualityChanged    EventType = "quality.changed" // a custom format or quality profile was created, changed or deleted
	EvFederationHint    EventType = "federation.hint"
	EvFederationApplied EventType = "federation.applied" // a peer's change was applied to the library
	EvQueueDownplayed   EventType = "queue.downplayed"   // the user sent stalled downloads to the bottom of their client queue
	EvSearchBundled     EventType = "search.bundled"     // searches asked for in quick succession ran as one bundle
	EvTorrentRemoved    EventType = "torrent.removed"    // a torrent lootarr did not grab left its client
	// A library file went missing and its release can be fetched again
	// from the stored magnet once the owner agrees.
	EvRedownloadOffered EventType = "torrent.redownload_offered"
	// EvIntegrationChanged: a download client, notifier, media server or
	// metadata provider was added, changed or removed in the web UI.
	EvIntegrationChanged EventType = "integration.changed"

	// A prioritised download's rescue: each rung of the ladder.
	EvPriorityStarted  EventType = "priority.started"
	EvPrioritySwitched EventType = "priority.switched"
	EvPriorityAsked    EventType = "priority.asked"
	EvPriorityListed   EventType = "priority.listed"
	EvPriorityNoted    EventType = "priority.noted"
	EvPriorityEnded    EventType = "priority.ended"

	// The library's recycle area and the files no item holds.
	EvFileRestored    EventType = "file.restored"    // a recycled file was put back
	EvLibraryScanned  EventType = "library.scanned"  // root folders were scanned for files no item holds
	EvUnmappedAdopted EventType = "unmapped.adopted" // a file found in a root folder was linked to its item in place
	EvUnmappedIgnored EventType = "unmapped.ignored" // a file found in a root folder was ignored or listed again

	// Storage lootarr needs went away, and came back for good.
	EvStorageAway EventType = "storage.away"
	EvStorageBack EventType = "storage.back"

	// Backup archives: written, failed, removed, and a restore's outcome.
	EvBackupCompleted     EventType = "backup.completed"
	EvBackupFailed        EventType = "backup.failed"
	EvBackupRemoved       EventType = "backup.removed"
	EvBackupRestored      EventType = "backup.restored"
	EvBackupRestoreFailed EventType = "backup.restore_failed"
)

// eventFlags records which events go to History (H) and SSE (S).
var eventFlags = map[EventType]struct{ History, Stream bool }{
	EvItemAdded: {true, true}, EvItemUpdated: {false, true}, EvItemDeleted: {true, true},
	EvItemAvailable: {false, true}, EvSearchCompleted: {false, true},
	EvGrabSent: {true, true}, EvGrabFailed: {true, true}, EvDecisionShadowed: {true, true}, EvClientShadowed: {true, true},
	EvDownloadProgress: {false, true}, EvDownloadState: {false, true},
	EvDownloadCompleted: {false, true}, EvDownloadFailed: {true, true}, EvDownloadRemoved: {true, true}, EvDownloadAssigned: {true, true},
	EvImportCompleted: {true, true}, EvImportBlocked: {true, true}, EvImportFailed: {true, true},
	EvPayloadRejected: {true, true}, EvFileRenamed: {true, true}, EvFileDeleted: {true, true},
	EvBlocklistAdded: {true, true}, EvBlocklistRemoved: {true, true},
	EvRuleActed: {true, true}, EvRuleRunCompleted: {false, true}, EvRuleUndone: {true, true},
	EvHealthChanged: {true, true}, EvRefreshAbandoned: {true, true}, EvConfigApplied: {true, true}, EvConfigApplyFailed: {true, true},
	EvConfigDrifted: {true, true}, EvMediaKindMode: {true, true}, EvPluginLoaded: {false, true}, EvPluginChanged: {true, true},
	EvJobUpdated: {false, true}, EvCommandUpdated: {false, true},
	EvMigrationProgress: {false, true}, EvMigrationComplete: {true, true},
	EvMCPCalled: {true, false}, EvQualityChanged: {true, true},
	EvFederationHint: {true, true}, EvFederationApplied: {true, true}, EvQueueDownplayed: {true, true},
	EvSearchBundled: {true, true}, EvTorrentRemoved: {true, true}, EvRedownloadOffered: {true, true}, EvIntegrationChanged: {true, true},
	EvPriorityStarted: {true, false}, EvPrioritySwitched: {true, false}, EvPriorityAsked: {true, false},
	EvPriorityListed: {true, false}, EvPriorityNoted: {true, false}, EvPriorityEnded: {true, false},
	EvFileRestored: {true, true}, EvLibraryScanned: {true, true}, EvUnmappedAdopted: {true, true}, EvUnmappedIgnored: {true, true},
	EvStorageAway: {true, true}, EvStorageBack: {true, true},
	EvBackupCompleted: {true, true}, EvBackupFailed: {true, true}, EvBackupRemoved: {true, true}, EvBackupRestored: {true, true}, EvBackupRestoreFailed: {true, true},
}

// Persisted reports whether the event belongs in History.
func (t EventType) Persisted() bool { return eventFlags[t].History }

// Streamed reports whether the event is sent on the SSE stream.
func (t EventType) Streamed() bool { return eventFlags[t].Stream }

// Known reports whether the type is in the catalogue.
func (t EventType) Known() bool { _, ok := eventFlags[t]; return ok }

// EventItem is an item snapshot carried by an event.
type EventItem struct {
	Ref    ItemRef  `json:"ref"`
	Title  string   `json:"title"`
	Tags   []string `json:"tags,omitempty"`
	Series string   `json:"series,omitempty"` // TV: the show an episode belongs to
}

// QualityChange is the data of a quality.changed event.
type QualityChange struct {
	Object string `json:"object"` // format | profile
	Key    string `json:"key"`
	Name   string `json:"name"`
	Action string `json:"action"` // created | updated | deleted
}

// Event is the envelope shared by History, SSE and the webhook notifier.
type Event struct {
	SchemaVersion int         `json:"schemaVersion"`
	EventID       string      `json:"eventId"`
	Type          EventType   `json:"type"`
	OccurredAt    time.Time   `json:"occurredAt"`
	Actor         string      `json:"actor"` // user|automation|plugin:<id>|system
	Imported      bool        `json:"imported,omitempty"`
	Kind          MediaKind   `json:"mediaKind,omitempty"`
	Items         []EventItem `json:"items,omitempty"`
	Data          any         `json:"data,omitempty"`
}

// HealthStatus is an integration's health state.
type HealthStatus string

const (
	HealthOK           HealthStatus = "ok"
	HealthDegraded     HealthStatus = "degraded"
	HealthBackedOff    HealthStatus = "backed_off"
	HealthFailing      HealthStatus = "failing"
	HealthActionNeeded HealthStatus = "action_needed"
	HealthDisabled     HealthStatus = "disabled"
)

// IntegrationRef identifies something whose health is tracked.
type IntegrationRef struct {
	Type string    `json:"type"` // indexer|downloader|metadata|mediaserver|notifier|rootFolder|disk|config|plugin|scheduler|backup|log
	Key  ObjectKey `json:"key"`
}

// IntegrationHealth is the shared health record.
type IntegrationHealth struct {
	Ref                 IntegrationRef `json:"ref"`
	Status              HealthStatus   `json:"status"`
	Since               time.Time      `json:"since"`
	LastOKAt            *time.Time     `json:"lastOkAt,omitempty"`
	LastErrorClass      string         `json:"lastErrorClass,omitempty"`
	LastErrorMessage    string         `json:"lastErrorMessage,omitempty"`
	ConsecutiveFailures int            `json:"consecutiveFailures"`
	NextRetryAt         *time.Time     `json:"nextRetryAt,omitempty"`
	FixHint             string         `json:"fixHint,omitempty"`
}
