// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"time"
)

// ── backfill list (writer: the federation worker) ───────────────────────────

// Backfill states.
const (
	BackfillPending  = "pending"  // not asked yet, or asked again once retry_at came
	BackfillFetching = "fetching" // a transfer from the peer runs
	BackfillDone     = "done"     // imported from the peer
	BackfillAbsent   = "absent"   // the peer lacks it (or this node refuses its copy); asked again at retry_at
	BackfillFailed   = "failed"   // the transfer failed; searches take over
)

// FedBackfill is one wanted unit a peer may hold.
type FedBackfill struct {
	Peer, ItemKey, Unit, Kind, State string
	Size                             int64 // bytes of the peer's copy, once known
	RetryAt, DoneAt                  time.Time
}

const backfillCols = "peer, item_key, unit, kind, state, size, retry_at, done_at"

func scanBackfill(r scanner) (b FedBackfill, err error) {
	var retry, done int64
	err = r.Scan(&b.Peer, &b.ItemKey, &b.Unit, &b.Kind, &b.State, &b.Size, &retry, &done)
	b.RetryAt, b.DoneAt = fromMSOrZero(retry), fromMSOrZero(done)
	return
}

// AddBackfill lists a unit unless the peer's row for it exists.
func (f Federation) AddBackfill(ctx context.Context, b FedBackfill) error {
	return f.exec(ctx, `INSERT INTO fed_backfill (`+backfillCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (peer, item_key, unit) DO NOTHING`,
		b.Peer, b.ItemKey, b.Unit, b.Kind, b.State, b.Size, msOrZero(b.RetryAt), msOrZero(b.DoneAt))
}

// SetBackfill records a unit's state, size and times.
func (f Federation) SetBackfill(ctx context.Context, b FedBackfill) error {
	return f.exec(ctx, `UPDATE fed_backfill SET state = ?, size = ?, retry_at = ?, done_at = ?
		WHERE peer = ? AND item_key = ? AND unit = ?`,
		b.State, b.Size, msOrZero(b.RetryAt), msOrZero(b.DoneAt), b.Peer, b.ItemKey, b.Unit)
}

// DeleteBackfill drops a unit that is no longer wanted.
func (f Federation) DeleteBackfill(ctx context.Context, b FedBackfill) error {
	return f.exec(ctx, "DELETE FROM fed_backfill WHERE peer = ? AND item_key = ? AND unit = ?", b.Peer, b.ItemKey, b.Unit)
}

// DueBackfill lists the peer's units to ask for now: pending or absent
// ones whose retry time came, by kind and item.
func (f Federation) DueBackfill(ctx context.Context, peer string, now time.Time, limit int) ([]FedBackfill, error) {
	return queryAll(ctx, f.s.R(), scanBackfill, "SELECT "+backfillCols+` FROM fed_backfill
		WHERE peer = ? AND state IN ('pending', 'absent') AND retry_at <= ? ORDER BY kind, item_key, unit LIMIT ?`,
		peer, ms(now), limit)
}

// BackfillIn lists every unit in state.
func (f Federation) BackfillIn(ctx context.Context, state string) ([]FedBackfill, error) {
	return queryAll(ctx, f.s.R(), scanBackfill, "SELECT "+backfillCols+" FROM fed_backfill WHERE state = ? ORDER BY peer, item_key, unit", state)
}

// ClearBackfill drops the peer's units of kind except those being fetched.
func (f Federation) ClearBackfill(ctx context.Context, peer, kind string) error {
	return f.exec(ctx, "DELETE FROM fed_backfill WHERE peer = ? AND kind = ? AND state <> 'fetching'", peer, kind)
}

// FedBackfillTotals sums a peer's units of one kind: done ones count when
// they finished at or after since (HourBytes: at or after hourAgo too).
type FedBackfillTotals struct {
	Done, DoneBytes, HourBytes int64
	Fetching, FetchingBytes    int64
	Pending, Absent, Failed    int64
	LastDone                   time.Time
}

// BackfillTotals sums the peer's units of kind.
func (f Federation) BackfillTotals(ctx context.Context, peer, kind string, since, hourAgo time.Time) (FedBackfillTotals, error) {
	var t FedBackfillTotals
	var last int64
	err := f.s.R().QueryRowContext(ctx, `SELECT
		count(*) FILTER (WHERE state = 'done' AND done_at >= ?1),
		coalesce(sum(size) FILTER (WHERE state = 'done' AND done_at >= ?1), 0),
		coalesce(sum(size) FILTER (WHERE state = 'done' AND done_at >= ?1 AND done_at >= ?2), 0),
		count(*) FILTER (WHERE state = 'fetching'),
		coalesce(sum(size) FILTER (WHERE state = 'fetching'), 0),
		count(*) FILTER (WHERE state = 'pending'),
		count(*) FILTER (WHERE state = 'absent'),
		count(*) FILTER (WHERE state = 'failed'),
		coalesce(max(done_at) FILTER (WHERE state = 'done' AND done_at >= ?1), 0)
		FROM fed_backfill WHERE peer = ?3 AND kind = ?4`, ms(since), ms(hourAgo), peer, kind).
		Scan(&t.Done, &t.DoneBytes, &t.HourBytes, &t.Fetching, &t.FetchingBytes, &t.Pending, &t.Absent, &t.Failed, &last)
	t.LastDone = fromMSOrZero(last)
	return t, err
}

// FedExperiment is the start of a (peer, kind) backfill measurement.
type FedExperiment struct {
	Peer, Kind string
	StartedAt  time.Time
}

// PutExperiment starts (or restarts) the measurement of a peer's kind.
func (f Federation) PutExperiment(ctx context.Context, e FedExperiment) error {
	return f.exec(ctx, `INSERT INTO fed_experiments (peer, kind, started_at) VALUES (?, ?, ?)
		ON CONFLICT (peer, kind) DO UPDATE SET started_at = excluded.started_at`, e.Peer, e.Kind, ms(e.StartedAt))
}

// Experiments lists every measurement by peer and kind.
func (f Federation) Experiments(ctx context.Context) ([]FedExperiment, error) {
	return queryAll(ctx, f.s.R(), func(r scanner) (e FedExperiment, err error) {
		err = scanAt(r, &e.StartedAt, &e.Peer, &e.Kind)
		return
	}, "SELECT peer, kind, started_at FROM fed_experiments ORDER BY peer, kind")
}
