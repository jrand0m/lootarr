// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/scheduler"
)

// baseBackoff is the first retry delay of a failing peer; it doubles per
// failure up to the sync interval.
const baseBackoff = 30 * time.Second

// peerState is a peer's in-memory runtime: consecutive failures and the
// armed retry.
type peerState struct {
	failures int
	retry    Timer
	syncing  bool      // a round is in flight
	down     time.Time // first failure of the current outage
}

// PeerRef is a peer's health record.
func PeerRef(id string) domain.IntegrationRef {
	return domain.IntegrationRef{Type: "peer", Key: domain.ObjectKey(id)}
}

// retryDelay is how long a peer that failed failures times in a row waits.
func retryDelay(cfg config.Federation, failures int) time.Duration {
	return scheduler.NextDelay(cfg.SyncInterval, failures, baseBackoff, cfg.SyncInterval)
}

// outcome records the result of talking to a peer: health, the peer row,
// and a retry with backoff after a failure.
func (s *Service) outcome(ctx context.Context, peer string, err error) {
	at := s.clock.Now()
	failures, down := s.countFailure(peer, err, at)
	_ = s.do(ctx, CmdSyncRound, func(ctx context.Context) error { return s.recordOutcome(ctx, peer, at, err) })
	if err == nil {
		s.d.Health.OK(PeerRef(peer))
		return
	}
	s.reportFailure(ctx, peer, err, at.Sub(down))
	if _, paused := pauseOf(err); !paused {
		s.armRetry(peer, retryDelay(s.d.Config(), failures))
	}
}

// countFailure updates the failure count and returns it with the start of
// the outage; success clears both and disarms the retry.
func (s *Service) countFailure(peer string, err error, at time.Time) (int, time.Time) {
	s.timersMu.Lock()
	defer s.timersMu.Unlock()
	st := s.peerState(peer)
	if err == nil {
		st.failures, st.down = 0, time.Time{}
		if st.retry != nil {
			st.retry.Stop()
			st.retry = nil
		}
		return st.failures, at
	}
	if st.failures == 0 {
		st.down = at
	}
	st.failures++
	return st.failures, st.down
}

func (s *Service) peerState(peer string) *peerState {
	if s.peers == nil {
		s.peers = map[string]*peerState{}
	}
	st, ok := s.peers[peer]
	if !ok {
		st = &peerState{}
		s.peers[peer] = st
	}
	return st
}

// armRetry schedules one more round with peer unless one is armed.
func (s *Service) armRetry(peer string, d time.Duration) {
	s.timersMu.Lock()
	defer s.timersMu.Unlock()
	st := s.peerState(peer)
	if st.retry != nil {
		return
	}
	st.retry = s.clock.AfterFunc(d, func() {
		s.timersMu.Lock()
		st.retry = nil
		s.timersMu.Unlock()
		s.background(func(ctx context.Context) {
			if p, ok := s.d.Config().Peers[peer]; ok {
				s.syncPeer(ctx, p)
			}
		})
	})
}

// recordOutcome keeps the last sync time or error on the peer row (worker).
func (s *Service) recordOutcome(ctx context.Context, peer string, at time.Time, err error) error {
	row, rerr := s.peerRow(ctx, peer)
	if rerr != nil {
		return rerr
	}
	row.LastError = ""
	if p, ok := pauseOf(err); ok {
		row.Paused = p.reason
	}
	if err != nil {
		row.LastError = err.Error()
	} else {
		row.LastSyncAt = &at
	}
	return s.d.Store.PutPeer(ctx, row)
}

// background runs fn for a timer while the service runs; Stop waits for it.
func (s *Service) background(fn func(context.Context)) {
	if !s.enter() {
		return
	}
	defer s.leave()
	fn(s.life)
}

// enter counts new background work; it reports false once the service
// stopped running. Work may start at any time, also while Settle waits.
func (s *Service) enter() bool {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if !s.running() {
		return false
	}
	s.bgN++
	return true
}

// leave ends background work counted by enter.
func (s *Service) leave() {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if s.bgN--; s.bgN == 0 {
		s.bgIdle.Broadcast()
	}
}

// Settle waits until no background work is in flight (shutdown and tests).
func (s *Service) Settle() {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	for s.bgN > 0 {
		s.bgIdle.Wait()
	}
}

// stopTimers disarms every timer.
func (s *Service) stopTimers() {
	s.timersMu.Lock()
	defer s.timersMu.Unlock()
	for _, t := range []*Timer{&s.pushTimer, &s.searchTimer} {
		if *t != nil {
			(*t).Stop()
			*t = nil
		}
	}
	for _, st := range s.peers {
		if st.retry != nil {
			st.retry.Stop()
			st.retry = nil
		}
	}
}
