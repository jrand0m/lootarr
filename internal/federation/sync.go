package federation

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// SyncJob is the anti-entropy job, run once per sync interval.
const SyncJob = "federation.sync"

// SyncAll retries what the library could not take yet, then runs one
// anti-entropy round with every configured peer. A peer that fails is
// reported and retried with backoff; it never fails the job.
func (s *Service) SyncAll(ctx context.Context) error {
	if err := s.ApplyPending(ctx); err != nil {
		s.d.Log.Warn("federation: retry pending", "err", err)
	}
	cfg := s.d.Config()
	for _, id := range slices.Sorted(maps.Keys(cfg.Peers)) {
		s.syncPeer(ctx, cfg.Peers[id])
	}
	if err := s.Compact(ctx); err != nil {
		s.d.Log.Warn("federation: compact", "err", err)
	}
	return nil
}

func (s *Service) syncPeer(ctx context.Context, p config.FederationPeer) {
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
// nothing new.
func (s *Service) pull(ctx context.Context, p config.FederationPeer) error {
	kinds := s.sharedWith(p.ID)
	for {
		seen, err := s.seen(ctx, kinds)
		if err != nil {
			return err
		}
		var page syncResponse
		if err := s.request(ctx, p, "/federation/v1/sync", vectorBody{Vector: seen}, &page); err != nil {
			return err
		}
		after, err := s.Merge(ctx, p.ID, page.Deltas)
		if err != nil || !page.More || maps.Equal(after, seen) {
			return err
		}
	}
}

// pushTo sends the changes of the shared kinds the peer has not
// acknowledged, a page at a time; it reports whether anything was sent.
func (s *Service) pushTo(ctx context.Context, p config.FederationPeer) (bool, error) {
	kinds := s.sharedWith(p.ID)
	sent := false
	for {
		stored, err := s.d.Store.Vector(ctx, p.ID)
		if err != nil {
			return sent, err
		}
		acked := vectorOf(stored).Only(kinds...)
		rows, err := s.d.Store.ChangesAfter(ctx, storedVector(pushFloor(acked, p.ID, kinds)), kindStrings(kinds), pageSize)
		if err != nil || len(rows) == 0 {
			return sent, err
		}
		batch := deltasRequest{}
		for _, c := range rows {
			var d crdt.Delta
			if err := json.Unmarshal([]byte(c.Delta), &d); err != nil {
				return sent, err
			}
			batch.Deltas = append(batch.Deltas, d)
		}
		var ack vectorBody
		if err := s.request(ctx, p, "/federation/v1/deltas", batch, &ack); err != nil {
			return true, err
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

// pushAll pushes to every configured peer that lacks something, except
// the peers sync is paused with.
func (s *Service) pushAll(ctx context.Context) {
	cfg := s.d.Config()
	paused, err := s.paused(ctx)
	if err != nil {
		s.d.Log.Warn("federation: push", "err", err)
		return
	}
	for _, id := range slices.Sorted(maps.Keys(cfg.Peers)) {
		if paused[id] {
			continue
		}
		if sent, err := s.pushTo(ctx, cfg.Peers[id]); sent || err != nil {
			s.outcome(ctx, id, err)
		}
	}
}
