// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// Stall rule names a verdict carries.
const (
	RuleStalled         = "stalled"
	RuleMetadataTimeout = "metadatatimeout"
)

// Default stall limits.
const (
	DefaultStalledAfter  = 48 * time.Hour
	DefaultMetadataAfter = 24 * time.Hour
)

// StallLimits are how long a download may show no life before it counts as
// dead; zero values mean the defaults.
type StallLimits struct {
	Stalled  time.Duration // stalled, no connections, metadata known
	Metadata time.Duration // magnet whose metadata never arrived
	From     time.Time     // idle time before it does not count (the storage was away)
}

// StallFinding says which stall rule matched and since when the download showed no life.
type StallFinding struct {
	Rule  string
	Since time.Time
}

// StallFallback is offered a dead download before anything is done to it. It
// returns true when it took the download over (the caller leaves it alone).
type StallFallback interface {
	TakeOver(ctx context.Context, d store.StoredDownload, v StallFinding) bool
}

// StallVerdict is the pure stall detection: it reports the rule that matches
// the download at now, or false when nothing matches or the signals are
// ambiguous (held downloads, unknown connection counts, activity in the
// future).
func StallVerdict(d store.StoredDownload, now time.Time, l StallLimits) (StallFinding, bool) {
	since, ok := lastLife(d, now)
	if !ok || d.OnHold() {
		return StallFinding{}, false
	}
	if since.Before(l.From) {
		since = l.From
	}
	switch {
	case d.Size == 0 && d.Protocol == domain.ProtoTorrent:
		return verdictAfter(RuleMetadataTimeout, since, now, orDefault(l.Metadata, DefaultMetadataAfter))
	case d.State == domain.StateStalled && d.Seeders == 0 && d.Peers == 0:
		return verdictAfter(RuleStalled, since, now, orDefault(l.Stalled, DefaultStalledAfter))
	}
	return StallFinding{}, false
}

// lastLife is the later of the client's last activity and the time the
// download was added; ok=false when that lies in the future.
func lastLife(d store.StoredDownload, now time.Time) (time.Time, bool) {
	since := d.AddedAt
	if d.LastActivityAt != nil && d.LastActivityAt.After(since) {
		since = *d.LastActivityAt
	}
	return since, !since.After(now)
}

func verdictAfter(rule string, since, now time.Time, limit time.Duration) (StallFinding, bool) {
	if now.Sub(since) < limit {
		return StallFinding{}, false
	}
	return StallFinding{Rule: rule, Since: since}, true
}

func orDefault(d, def time.Duration) time.Duration {
	if d <= 0 {
		return def
	}
	return d
}
