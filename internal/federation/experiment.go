// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/store"
)

// Backfill experiments measure how fast a kind moves from a peer: each
// (peer, kind) backfill has a start time, set when the pair first
// backfills and reset when the owner restarts it, and its numbers are read
// from the backfill list and the running transfers.

// ErrNotBackfilling says the peer does not backfill the kind.
var ErrNotBackfilling = errors.New("this peer does not backfill the kind: share it and set fallback.held to automatic")

// ExperimentView is the progress of one (peer, kind) backfill.
type ExperimentView struct {
	Peer      string           `json:"peer"`
	Kind      domain.MediaKind `json:"kind"`
	StartedAt time.Time        `json:"startedAt"`
	// Items are units (movies, episodes, albums) to fetch from the peer.
	ItemsTotal     int64 `json:"itemsTotal"`
	ItemsDone      int64 `json:"itemsDone"`
	ItemsRemaining int64 `json:"itemsRemaining"`
	ItemsMissing   int64 `json:"itemsMissing"` // the peer lacks them (or this node refuses its copy)
	ItemsFailed    int64 `json:"itemsFailed"`  // left to searches
	BytesTotal     int64 `json:"bytesTotal"`
	BytesDone      int64 `json:"bytesDone"` // imported plus fetched by running transfers
	BytesRemaining int64 `json:"bytesRemaining"`
	// Estimated is set while some units were not asked for yet: their
	// size is the average of the known ones.
	Estimated bool `json:"estimated"`
	// Rate is bytes per second since the start; HourRate over the last hour
	// (imported units only).
	Rate       int64      `json:"rate"`
	HourRate   int64      `json:"hourRate"`
	ETA        *time.Time `json:"eta,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// experimentView computes an experiment's progress (pure).
func experimentView(e store.FedExperiment, t store.FedBackfillTotals, inflight int64, now time.Time) ExperimentView {
	v := ExperimentView{Peer: e.Peer, Kind: domain.MediaKind(e.Kind), StartedAt: e.StartedAt, ItemsDone: t.Done,
		ItemsRemaining: t.Fetching + t.Pending, ItemsMissing: t.Absent, ItemsFailed: t.Failed, Estimated: t.Pending > 0}
	v.ItemsTotal = v.ItemsDone + v.ItemsRemaining
	known, knownBytes := t.Done+t.Fetching, t.DoneBytes+t.FetchingBytes
	v.BytesTotal = knownBytes
	if known > 0 {
		v.BytesTotal += knownBytes / known * t.Pending
	}
	v.BytesDone = t.DoneBytes + inflight
	v.BytesRemaining = max(v.BytesTotal-v.BytesDone, 0)
	elapsed := now.Sub(e.StartedAt)
	v.Rate = perSecond(v.BytesDone, elapsed)
	v.HourRate = perSecond(t.HourBytes, min(elapsed, time.Hour))
	switch {
	case v.ItemsRemaining == 0 && v.ItemsDone > 0:
		at := t.LastDone
		v.FinishedAt, v.BytesRemaining = &at, 0
	case v.Rate > 0 && v.BytesRemaining > 0:
		at := now.Add(time.Duration(v.BytesRemaining/v.Rate) * time.Second)
		v.ETA = &at
	}
	return v
}

// perSecond is n over d in whole units per second; 0 for no time.
func perSecond(n int64, d time.Duration) int64 {
	if secs := int64(d / time.Second); secs > 0 {
		return n / secs
	}
	return 0
}

// Experiments lists the progress of every backfill experiment.
func (s *Service) Experiments(ctx context.Context) ([]ExperimentView, error) {
	rows, err := s.d.Store.Experiments(ctx)
	if err != nil {
		return nil, err
	}
	active, err := s.d.Store.TransfersIn(ctx, string(peerdl.StateQueued), string(peerdl.StateDownloading), string(peerdl.StateStalled))
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	out := []ExperimentView{}
	for _, e := range rows {
		t, err := s.d.Store.BackfillTotals(ctx, e.Peer, e.Kind, e.StartedAt, now.Add(-time.Hour))
		if err != nil {
			return nil, err
		}
		out = append(out, experimentView(e, t, inflightOf(active, e), now))
	}
	return out, nil
}

// inflightOf sums the bytes running transfers of the experiment's peer and
// kind fetched so far.
func inflightOf(active []store.FedTransfer, e store.FedExperiment) int64 {
	var n int64
	for _, t := range active {
		if k, err := crdt.ParseItemKey(t.ItemKey); err == nil && t.Peer == e.Peer && string(k.Kind()) == e.Kind {
			n += t.Done
		}
	}
	return n
}

// StartExperiment (re)starts the peer's backfill of kind: the clock starts
// now, the units not being fetched are dropped and listed again, and a
// pass runs.
func (s *Service) StartExperiment(ctx context.Context, peer string, kind domain.MediaKind) error {
	p := sharePair{peer, kind}
	if !slices.Contains(s.backfillPairs(), p) {
		return ErrNotBackfilling
	}
	s.fill.mu.Lock()
	err := s.do(ctx, CmdBackfill, func(ctx context.Context) error {
		if err := s.d.Store.PutExperiment(ctx, store.FedExperiment{Peer: peer, Kind: string(kind), StartedAt: s.clock.Now()}); err != nil {
			return err
		}
		return s.d.Store.ClearBackfill(ctx, peer, string(kind))
	})
	if err == nil {
		delete(s.fill.scanned, p)
		err = s.rescanDue(ctx, p)
	}
	s.fill.mu.Unlock()
	if err == nil {
		s.backfillSoon()
	}
	return err
}

// ensureExperiments starts the clock of pairs that backfill for the first
// time (fill lock held).
func (s *Service) ensureExperiments(ctx context.Context, pairs []sharePair) error {
	rows, err := s.d.Store.Experiments(ctx)
	if err != nil {
		return err
	}
	return s.do(ctx, CmdBackfill, func(ctx context.Context) error {
		for _, p := range pairs {
			known := slices.ContainsFunc(rows, func(e store.FedExperiment) bool { return e.Peer == p.peer && e.Kind == string(p.kind) })
			if known {
				continue
			}
			if err := s.d.Store.PutExperiment(ctx, store.FedExperiment{Peer: p.peer, Kind: string(p.kind), StartedAt: s.clock.Now()}); err != nil {
				return err
			}
		}
		return nil
	})
}
