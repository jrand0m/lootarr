// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

// Typed `data` payloads of the Event Catalogue. In-process consumers type
// assert ev.Data to these; History and SSE serialise them as JSON.

import "time"

// ItemEventData is the data of item.added|updated|deleted|available.
type ItemEventData struct {
	Origin       string   `json:"origin,omitempty"` // user | list | import | migration
	Path         string   `json:"path,omitempty"`
	Monitored    bool     `json:"monitored"`
	SearchNow    bool     `json:"searchNow,omitempty"`
	Reason       string   `json:"reason,omitempty"` // item.available: min_availability
	Changed      []string `json:"changed,omitempty"`
	FilesDeleted bool     `json:"filesDeleted,omitempty"`
	Node         string   `json:"node,omitempty"` // origin node id of a replicated change
}

// FederationHintData is the data of federation.hint: what became of a peer's
// release hint for an item.
type FederationHintData struct {
	ItemKey string `json:"itemKey"`
	Outcome string `json:"outcome"` // used | rejected | no-match | no-indexer
	Reason  string `json:"reason,omitempty"`
	Peer    string `json:"peer,omitempty"`
}

// FederationAppliedData is the data of federation.applied: a change from a
// peer that was applied to the library.
type FederationAppliedData struct {
	ItemKey    string   `json:"itemKey"`
	OriginNode string   `json:"originNode"`
	OriginName string   `json:"originName,omitempty"`
	Ops        []string `json:"ops"`
}

// GrabEventData is the data of grab.sent|failed.
type GrabEventData struct {
	GrabID     int64        `json:"grabId,omitempty"`
	DownloadID int64        `json:"downloadId,omitempty"`
	Release    Release      `json:"release"`
	Decision   Decision     `json:"decision"`
	Origin     SearchOrigin `json:"origin"`
	Downloader ObjectKey    `json:"downloader,omitempty"`
	ClientID   string       `json:"clientId,omitempty"`
	Override   bool         `json:"override,omitempty"`
	Reason     string       `json:"reason,omitempty"`
	Replaces   int64        `json:"replaces,omitempty"`
}

// DownloadEventData is the data of download.*.
type DownloadEventData struct {
	DownloadID   int64           `json:"downloadId"`
	GrabID       int64           `json:"grabId"`
	Downloader   ObjectKey       `json:"downloader"`
	ClientID     string          `json:"clientId"`
	Title        string          `json:"title"`
	From         DownloadState   `json:"from,omitempty"`
	To           DownloadState   `json:"to,omitempty"`
	Actor        Actor           `json:"requestedBy,omitempty"`
	Reason       string          `json:"reason,omitempty"`
	Progress     float64         `json:"progress,omitempty"`
	Speed        int64           `json:"speed,omitempty"`
	ETASeconds   int64           `json:"eta,omitempty"`
	SavePath     string          `json:"savePath,omitempty"`
	ContentPath  string          `json:"contentPath,omitempty"`
	Protocol     Protocol        `json:"protocol,omitempty"`
	Release      ReleaseIdentity `json:"release"`
	FilesDeleted bool            `json:"filesDeleted,omitempty"`
	Cause        string          `json:"cause,omitempty"` // user | external | unsafe_payload | downloader
	Blocklist    bool            `json:"blocklist,omitempty"`
	Research     bool            `json:"research,omitempty"`
	Held         bool            `json:"held,omitempty"`         // on hold: automation leaves it alone
	FilesRemoved int             `json:"filesRemoved,omitempty"` // files deleted with the download
	FilesKept    int             `json:"filesKept,omitempty"`    // files kept because the library uses them
}

// TorrentEventData is the data of torrent.removed: a torrent lootarr did
// not grab left its client.
type TorrentEventData struct {
	TorrentID    int64  `json:"torrentId"`
	Client       string `json:"client"`
	InfoHash     string `json:"infoHash"`
	Name         string `json:"name"`
	Reason       string `json:"reason"`
	Cause        string `json:"cause"`
	By           string `json:"by"`
	FilesRemoved int    `json:"filesRemoved"`
	FilesKept    int    `json:"filesKept"`
}

// RedownloadOfferData is the data of torrent.redownload_offered.
type RedownloadOfferData struct {
	Offer     int64   `json:"offerId"`
	TorrentID int64   `json:"torrentId"`
	Name      string  `json:"name"` // the release
	Item      ItemRef `json:"item"`
	Path      string  `json:"path"` // the missing library file
}

// DownloadAssignedData is the data of download.assigned: what the user made
// a download for, before and after.
type DownloadAssignedData struct {
	DownloadID   int64     `json:"downloadId"`
	Title        string    `json:"title"`
	Downloader   ObjectKey `json:"downloader"`
	FromKind     MediaKind `json:"fromKind,omitempty"`
	ToKind       MediaKind `json:"toKind"`
	FromCategory string    `json:"fromCategory,omitempty"`
	ToCategory   string    `json:"toCategory"`
	Links        []ItemRef `json:"links"`
	Imported     bool      `json:"imported,omitempty"` // handed to the import at once
}

// ClientActionData is the data of downloader.shadowed: the write that would
// have been sent to a download client.
type ClientActionData struct {
	Downloader ObjectKey      `json:"downloader"`
	DownloadID int64          `json:"downloadId,omitempty"` // 0 for a client-wide action
	ClientID   string         `json:"clientId,omitempty"`
	Title      string         `json:"title,omitempty"`
	Action     string         `json:"action"`
	Args       map[string]any `json:"args,omitempty"`
}

// Payload stages.
const (
	StagePreDownload  = "pre-download"
	StagePostDownload = "post-download"
)

// PayloadEventData is the data of payload.rejected.
type PayloadEventData struct {
	DownloadID int64           `json:"downloadId"`
	Stage      string          `json:"stage"`
	Verdict    string          `json:"verdict"`
	Files      []string        `json:"files"`
	Release    ReleaseIdentity `json:"release"`
}

// ImportEventData is the data of import.completed|blocked|failed.
type ImportEventData struct {
	Outcome ImportOutcome `json:"outcome"`
	Folders []string      `json:"folders,omitempty"` // item folders that changed (media-server refresh)
}

// SearchEventData is the data of search.completed.
type SearchEventData struct {
	Origin   SearchOrigin `json:"origin"`
	Indexers int          `json:"indexers"`
	Failed   int          `json:"failed"`
	Releases int          `json:"releases"`
	Accepted int          `json:"accepted"`
	Grabbed  string       `json:"grabbed,omitempty"` // release title
	// Rejections are the rules that rejected the most releases, most first.
	Rejections []ReasonCount `json:"rejections,omitempty"`
}

// SearchBundledData describes a bundle of searches: what was asked for and
// how much the indexers were asked.
type SearchBundledData struct {
	Items   int   `json:"items"`             // episodes or albums asked for
	Seasons []int `json:"seasons,omitempty"` // TV: the seasons they belong to
	// Searches ran on Indexers indexers; without stored answers each would
	// have sent one search to each indexer (WithoutStored).
	Searches      int `json:"searches"`
	Indexers      int `json:"indexers"`
	WithoutStored int `json:"withoutStored"`
	// Sent searches went to an indexer; Stored were answered from stored answers.
	Sent   int `json:"sent"`
	Stored int `json:"stored"`
	// Message says it in one line for History.
	Message string `json:"message"`
}

// ReasonCount is how many releases of one search a rule rejected, with
// one of its messages as an example.
type ReasonCount struct {
	RuleID   string         `json:"ruleId"`
	Category ReasonCategory `json:"category"`
	Message  string         `json:"message"`
	Count    int            `json:"count"`
}

// FileEventData is the data of file.deleted|renamed.
type FileEventData struct {
	Path        string `json:"path"`
	OldPath     string `json:"oldPath,omitempty"`
	Reason      string `json:"reason,omitempty"`
	RecyclePath string `json:"recyclePath,omitempty"`
}

// ScanReport is the data of library.scanned: what one scan of the root
// folders found.
type ScanReport struct {
	Roots       []ScanRoot `json:"roots"`
	Unmapped    int        `json:"unmapped"`    // entries listed after the scan
	Added       int        `json:"added"`       // entries new in this scan
	Removed     int        `json:"removed"`     // entries whose file went away
	Ignored     int        `json:"ignored"`     // entries the owner ignored
	Unavailable int        `json:"unavailable"` // root folders skipped as unreachable
	TookMS      int64      `json:"tookMs"`
	Reason      string     `json:"reason"`
}

// ScanRoot is one root folder of a scan.
type ScanRoot struct {
	Path      string    `json:"path"`
	Kind      MediaKind `json:"kind"`
	Available bool      `json:"available"`
	Files     int       `json:"files"` // media files seen
	Unmapped  int       `json:"unmapped"`
	Added     int       `json:"added"`
	Removed   int       `json:"removed"`
}

// UnmappedEventData is the data of unmapped.adopted|ignored.
type UnmappedEventData struct {
	Path         string `json:"path"`
	Root         string `json:"root"`
	Confidence   string `json:"confidence,omitempty"`
	ReplacedPath string `json:"replacedPath,omitempty"` // the file that moved to the recycle area
	Ignored      *bool  `json:"ignored,omitempty"`      // set for unmapped.ignored
}

// BlocklistEventData is the data of blocklist.added|removed.
type BlocklistEventData struct {
	Entry BlocklistEntry `json:"entry"`
}

// RuleEventData is the data of rule.acted|run_completed|undone.
type RuleEventData struct {
	RuleID         string         `json:"ruleId"`
	Mode           string         `json:"mode"`
	ActionID       int64          `json:"actionId,omitempty"`
	Classification string         `json:"classification,omitempty"`
	Evidence       map[string]any `json:"evidence,omitempty"`
	Ops            []string       `json:"ops,omitempty"`
	UndoAvailable  bool           `json:"undoAvailable,omitempty"`
	Counts         map[string]int `json:"counts,omitempty"`
	RunID          int64          `json:"runId,omitempty"`
}

// RefreshEventData is the data of refresh.abandoned.
type RefreshEventData struct {
	Server   ObjectKey `json:"server"`
	Paths    []string  `json:"paths"`
	Attempts int       `json:"attempts"`
	Reason   string    `json:"reason"`
}

// ModeEventData is the data of mediakind.mode_changed.
type ModeEventData struct {
	Kind MediaKind `json:"kind"`
	From KindMode  `json:"from"`
	To   KindMode  `json:"to"`
}

// PriorityEventData is the data of priority.*: a prioritised download's
// rescue at one rung.
type PriorityEventData struct {
	PriorityID int64          `json:"priorityId"`
	DownloadID int64          `json:"downloadId"`
	Title      string         `json:"title"`
	Step       string         `json:"step"`
	From       *PrioritySide  `json:"from,omitempty"`
	To         *PrioritySide  `json:"to,omitempty"`
	Levels     []PriorityRung `json:"levels,omitempty"`
	Count      int            `json:"count,omitempty"`
	Note       string         `json:"note,omitempty"`
	Why        string         `json:"why,omitempty"`
	RetryAt    *time.Time     `json:"retryAt,omitempty"`
	Downloader ObjectKey      `json:"downloader,omitempty"`
	QueuePos   int            `json:"queuePos,omitempty"`
	NoQueue    bool           `json:"noQueue,omitempty"`
}

// PrioritySide is one download of a switch.
type PrioritySide struct {
	DownloadID int64  `json:"downloadId"`
	Title      string `json:"title"`
	Level      string `json:"level"`
	Seeders    int    `json:"seeders"`
}

// PriorityRung is a lower quality level on offer with its best seeder count.
type PriorityRung struct {
	Level   string `json:"level"`
	Seeders int    `json:"seeders"`
}

// BackupEventData is the data of backup.completed, backup.failed and
// backup.removed.
type BackupEventData struct {
	File       string `json:"file,omitempty"`
	SizeBytes  int64  `json:"sizeBytes,omitempty"`
	Kind       string `json:"kind"`
	Reason     string `json:"reason"` // scheduled | manual | cli | before restore | retention | deleted
	DurationMs int64  `json:"durationMs,omitempty"`
	Error      string `json:"error,omitempty"`
}

// RestoreEventData is the data of backup.restored and backup.restore_failed.
type RestoreEventData struct {
	Archive       string `json:"archive"`
	BeforeArchive string `json:"beforeArchive,omitempty"`
	FromVersion   string `json:"fromVersion,omitempty"`
	SchemaVersion int    `json:"schemaVersion,omitempty"`
	RequestedBy   string `json:"requestedBy,omitempty"`
	Error         string `json:"error,omitempty"`
}

// IntegrationChange is the data of an integration.changed event: what the
// owner changed in the web UI. Fields names the changed settings, never
// their values.
type IntegrationChange struct {
	Section     string   `json:"section"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Plugin      string   `json:"plugin"`
	Action      string   `json:"action"` // created | updated | enabled | disabled | deleted
	Fields      []string `json:"fields,omitempty"`
	Test        string   `json:"test,omitempty"` // passed | failed | skipped
	SavedAnyway bool     `json:"savedAnyway,omitempty"`
}

// ConfigApply is the data of config.applied and config.apply_failed: why
// the config was (or was not) applied and what changed.
type ConfigApply struct {
	Reason    string   `json:"reason"` // start | file-changed | invalid | missing
	Source    string   `json:"source"` // file | args | env | defaults
	Path      string   `json:"path,omitempty"`
	Live      []string `json:"live,omitempty"`      // sections applied live
	Bootstrap []string `json:"bootstrap,omitempty"` // sections waiting for a restart
	Error     string   `json:"error,omitempty"`
}
