// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"maps"
	"slices"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// SyncJob is the anti-entropy job, run once per sync interval.
const SyncJob = "federation.sync"

// SyncAll retries what the library could not take yet, then runs one
// anti-entropy round with every configured peer. A peer that fails is
// reported and retried with backoff; it never fails the job.
func (s *Service) SyncAll(ctx context.Context) error {
	s.warnErr("retry pending", s.ApplyPending(ctx))
	cfg := s.d.Config()
	for _, id := range slices.Sorted(maps.Keys(cfg.Peers)) {
		s.syncPeer(ctx, cfg.Peers[id])
	}
	s.warnErr("compact", s.Compact(ctx))
	s.warnErr("backfill", s.Backfill(ctx))
	return nil
}

func (s *Service) syncPeer(ctx context.Context, p config.FederationPeer) {
	s.setSyncing(p.ID, true)
	defer s.setSyncing(p.ID, false)
	s.outcome(ctx, p.ID, s.round(ctx, p))
}

// round says hello, pulls what this node lacks and pushes what the peer
// lacks.
func (s *Service) round(ctx context.Context, p config.FederationPeer) error {
	kinds := s.sharedWith(p.ID)
	mine, err := s.hello(ctx, p.ID)
	if err != nil {
		return err
	}
	var theirs Hello
	if err := s.request(ctx, p, "/federation/v1/hello", mine, &theirs); err != nil {
		return err
	}
	if err := checkAnswer(p.ID, mine, theirs); err != nil {
		return err
	}
	err = s.do(ctx, CmdSyncRound, func(ctx context.Context) error { return s.recordHello(ctx, p.ID, theirs, kinds) })
	if err != nil {
		return err
	}
	if err := s.pull(ctx, p); err != nil {
		return err
	}
	_, err = s.pushTo(ctx, p)
	return err
}

// pull asks for changes until the peer has no more or a page brings
// nothing new, then fetches the full state of the kinds whose changes the
// peer no longer holds.
func (s *Service) pull(ctx context.Context, p config.FederationPeer) error {
	snapshot, err := s.pullChanges(ctx, p)
	for _, kind := range snapshot {
		if err == nil {
			err = s.fetchState(ctx, p, kind)
		}
	}
	return err
}

func (s *Service) pullChanges(ctx context.Context, p config.FederationPeer) ([]domain.MediaKind, error) {
	kinds := s.sharedWith(p.ID)
	var snapshot []domain.MediaKind
	for {
		seen, err := s.seen(ctx, kinds)
		if err != nil {
			return nil, err
		}
		var page syncResponse
		if err := s.request(ctx, p, "/federation/v1/sync", vectorBody{Vector: seen}, &page); err != nil {
			return nil, err
		}
		snapshot = union(snapshot, page.Snapshot)
		after, err := s.Merge(ctx, p.ID, page.Deltas)
		if err != nil || !page.More || maps.Equal(after, seen) {
			return snapshot, err
		}
	}
}

// pushTo sends the changes of the shared kinds the peer has not
// acknowledged, a page at a time; it reports whether anything was sent.
func (s *Service) pushTo(ctx context.Context, p config.FederationPeer) (bool, error) {
	kinds := s.sharedWith(p.ID)
	sent := false
	for {
		acked, rows, err := s.unsent(ctx, p.ID, pageSize)
		if err != nil || len(rows) == 0 {
			return sent, err
		}
		var batch deltasRequest
		if batch.Deltas, err = deltasOf(rows); err != nil {
			return sent, err
		}
		var ack vectorBody
		if err := s.request(ctx, p, "/federation/v1/deltas", batch, &ack); err != nil {
			return sent, err
		}
		sent = true
		ackd := ack.Vector.Only(kinds...)
		if err := s.do(ctx, CmdSyncRound, func(ctx context.Context) error { return s.acknowledge(ctx, p.ID, ackd) }); err != nil {
			return sent, err
		}
		if len(rows) < pageSize || maps.Equal(ackd, acked) {
			return sent, nil
		}
	}
}

// unsent is what peer acknowledged and up to limit changes of the kinds
// it shares that it is not known to hold.
func (s *Service) unsent(ctx context.Context, peer string, limit int) (crdt.VersionVector, []store.FedChange, error) {
	kinds := s.sharedWith(peer)
	floor, acked, err := s.unsentFloor(ctx, peer, kinds)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.d.Store.ChangesAfter(ctx, storedVector(floor), kinds, limit)
	return acked, rows, err
}

// pushOrGreet pushes to a peer that said hello in this node's mode; a peer
// that did not and lacks something gets a full round, which says hello
// first. It reports whether anything was attempted.
func (s *Service) pushOrGreet(ctx context.Context, p config.FederationPeer, greeted bool) (bool, error) {
	if greeted {
		return s.pushTo(ctx, p)
	}
	_, rows, err := s.unsent(ctx, p.ID, 1)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	return true, s.round(ctx, p)
}

// schedulePush arms the push timer unless it is armed: local changes are
// gathered for the push delay, then sent to every peer sharing their kind.
func (s *Service) schedulePush() {
	s.timersMu.Lock()
	defer s.timersMu.Unlock()
	if s.pushTimer != nil {
		return
	}
	s.pushTimer = s.clock.AfterFunc(s.d.Config().PushDelay, func() {
		s.timersMu.Lock()
		s.pushTimer = nil
		s.timersMu.Unlock()
		s.background(s.pushAll)
	})
}

// pushAll pushes to every configured peer that lacks something. A peer
// that has not said hello in this node's mode gets a full round instead;
// a paused one gets nothing.
func (s *Service) pushAll(ctx context.Context) {
	cfg := s.d.Config()
	ready, paused, err := s.pushable(ctx)
	if err != nil {
		s.d.Log.Warn("federation: push", "err", err)
		return
	}
	for _, id := range slices.Sorted(maps.Keys(cfg.Peers)) {
		if paused[id] {
			continue
		}
		if sent, err := s.pushOrGreet(ctx, cfg.Peers[id], ready[id]); sent || err != nil {
			s.outcome(ctx, id, err)
		}
	}
}
