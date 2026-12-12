// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package marks

// The meanings of the vocabulary, one constant per key of marks.json, so a
// typo is a compile error.
const (
	KindMovie  = "kind.movie"
	KindSeries = "kind.series"
	KindMusic  = "kind.music"
	KindBook   = "kind.book"
	KindOther  = "kind.other"

	StatusDownloading = "status.downloading"
	StatusSeeding     = "status.seeding"
	StatusStalled     = "status.stalled"
	StatusQueued      = "status.queued"
	StatusPaused      = "status.paused"
	StatusCompleted   = "status.completed"
	StatusFailed      = "status.failed"
	StatusRemoved     = "status.removed"

	ProgressFull    = "progress.full"
	ProgressPartial = "progress.partial"
	ProgressEmpty   = "progress.empty"

	HealthFailing = "health.failing"
	HealthWarning = "health.warning"
	HealthFine    = "health.fine"

	OutcomeDone    = "outcome.done"
	OutcomeRefused = "outcome.refused"
	OutcomeWaiting = "outcome.waiting"

	ActionPriority = "action.priority"
	ActionDownload = "action.download"
	ActionSearch   = "action.search"
	ActionRemove   = "action.remove"
	ActionRefresh  = "action.refresh"
	ActionResume   = "action.resume"
	ActionMagnet   = "action.magnet"

	FactRating  = "fact.rating"
	FactLibrary = "fact.library"

	NoteWarning = "note.warning"
	NoteInfo    = "note.info"

	// Neutral glyphs: the same in both families.
	SpeedDown   = "speed.down"
	SpeedUp     = "speed.up"
	NavPrevious = "nav.previous"
	NavNext     = "nav.next"
	NavBack     = "nav.back"
	NavOpen     = "nav.open"
	NavOutside  = "nav.outside"
	ChoiceOn    = "choice.on"
	ChoiceOff   = "choice.off"
	Separator   = "sep"
	Cut         = "cut"
)

// Statuses are the download statuses in legend order.
var Statuses = []string{StatusDownloading, StatusSeeding, StatusStalled, StatusQueued, StatusPaused, StatusCompleted, StatusFailed, StatusRemoved}

// required are the meanings every message relies on.
var required = []string{
	KindMovie, KindSeries, KindMusic, KindBook, KindOther,
	StatusDownloading, StatusSeeding, StatusStalled, StatusQueued, StatusPaused, StatusCompleted, StatusFailed,
	ProgressFull, ProgressPartial, ProgressEmpty,
	HealthFailing, HealthWarning, HealthFine,
	OutcomeDone, OutcomeRefused, OutcomeWaiting,
	ActionPriority, ActionDownload, ActionSearch, ActionRemove, ActionRefresh, ActionResume,
	StatusRemoved, ActionMagnet,
	FactRating, FactLibrary, NoteWarning, NoteInfo,
	SpeedDown, SpeedUp, NavPrevious, NavNext, NavBack, NavOpen, NavOutside, ChoiceOn, ChoiceOff, Separator, Cut,
}

// MessageTypes are the bot's message types a mark may be used in.
var MessageTypes = []string{"status", "card", "pick", "confirm", "priority", "rung", "notify", "health", "results", "item",
	"season", "episodes", "artist", "album", "profile", "added", "remove", "pairing", "help", "error",
	"cleanup", "offer", "magnet", "progress"}
