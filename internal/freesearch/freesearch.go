// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package freesearch is free text search across every indexer at once. It
// asks the chosen indexers through the same per-indexer fan-out item
// searches use (each keeps its time budget, query limit, rate-limit wait and
// health reporting), streams every indexer's progress and releases as they
// arrive, keeps the results for a short while so one can be decided for a
// library item and grabbed through that kind's own grab path, and suggests
// the library items a release title names.
package freesearch

import (
	"context"
	"log/slog"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/indexers"
)

// Deps wires the service.
type Deps struct {
	// Configured lists every configured indexer, usable or not.
	Configured func(context.Context) ([]indexers.Row, error)
	// Indexers are the usable indexers; a free search asks them anew, so they
	// must not answer from stored answers.
	Indexers func() []automation.Indexer
	Modes    domain.Modes
	// Recent is the recent-release store the kinds' grab paths read.
	Recent automation.RecentStore
	// Deciders decide a recent release for an item of their kind, as a grab
	// would; a kind without one cannot be grabbed from free search.
	Deciders map[domain.MediaKind]Decider
	// Library is walked for the items a release can be grabbed for.
	Library Library
	// Queries is the per-indexer query log the query limits read and write.
	Queries automation.QueryLog
	// Budget is how long one indexer may take to answer; 0 = automation.IndexerBudget.
	Budget time.Duration
	Now    func() time.Time
	Log    *slog.Logger
}

// Service runs free searches and keeps their results for a while.
type Service struct {
	d       Deps
	results *Results
}

// New returns the service. It starts nothing: no goroutine, no job.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d, results: NewResults(d.Now, d.Log)}
}

// Indexer states in a free search.
const (
	StatePending = "pending" // asked, no answer yet
	StateQueued  = "queued"  // waiting for a rate-limit slot (Until)
	StateOK      = "ok"      // answered (Count releases kept)
	StateSkipped = "skipped" // not asked (Reason)
	StateFailed  = "failed"  // answered with an error
	StateTimeout = "timeout" // no answer within the budget
)

// Reasons an indexer was not asked.
const (
	ReasonDisabled    = "disabled"    // switched off in the settings
	ReasonUnavailable = "unavailable" // not running, or its health needs attention
	ReasonKind        = "kind"        // it serves none of the kind's categories
	ReasonQueryLimit  = "query_limit" // its query limit is used up until Until
	ReasonRateLimit   = "rate_limit"  // its next rate-limit slot (Until) is past the budget
)

// Outcome is one indexer's state in a free search, streamed as it changes.
type Outcome struct {
	Source     domain.ObjectKey `json:"source"`
	Name       string           `json:"name"`
	State      string           `json:"state"`
	Reason     string           `json:"reason,omitempty"`
	Until      *time.Time       `json:"until,omitempty"`
	Count      int              `json:"count"`
	Ms         int64            `json:"ms"`
	ErrorClass string           `json:"errorClass,omitempty"`
	Message    string           `json:"message,omitempty"`
	Final      bool             `json:"final"` // the indexer is done
}

// Result is one release as one indexer returned it. Releases with the same
// Key are the same release found on several indexers.
type Result struct {
	Key     string            `json:"key"`
	Release domain.Release    `json:"release"`
	Indexer domain.IndexerRef `json:"indexer"`
}
