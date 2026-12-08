// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// Why an item waits in the search queue.
const (
	reasonHintWait  = "hint-wait"  // replicated add: give a peer's hint time to arrive
	reasonBootstrap = "bootstrap"  // joined an existing library: paced like any other
	reasonHintRetry = "hint-retry" // a hint failed: search normally later
)

// paceWindow is the span searchesPerHour counts over.
const paceWindow = time.Hour

// queueSearch puts a replicated item in the search queue, due after the
// hint wait, and re-arms the queue's timer (worker).
func (s *Service) queueSearch(ctx context.Context, key crdt.ItemKey, reason string) error {
	due := s.clock.Now().Add(s.d.Config().HintWait)
	if err := s.d.Store.QueueSearch(ctx, store.FedSearch{ItemKey: key.String(), Due: due, Reason: reason}); err != nil {
		return err
	}
	return s.armSearch(ctx)
}

// dropSearch takes an item out of the queue (worker).
func (s *Service) dropSearch(ctx context.Context, key crdt.ItemKey) error {
	return s.d.Store.DequeueSearch(ctx, key.String())
}

// armSearch arms the one queue timer at the time the next search may run:
// the earliest due time, or later when the hour's pace is used up. An empty
// queue arms nothing (worker).
func (s *Service) armSearch(ctx context.Context) error {
	next, ok, err := s.d.Store.NextSearch(ctx)
	if err != nil {
		return err
	}
	s.timersMu.Lock()
	defer s.timersMu.Unlock()
	if s.searchTimer != nil {
		s.searchTimer.Stop()
		s.searchTimer = nil
	}
	if !ok {
		return nil
	}
	now := s.clock.Now()
	at := laterTime(next.Due, s.nextSlot(now))
	s.searchTimer = s.clock.AfterFunc(at.Sub(now), s.releaseSearches)
	return nil
}

// releaseSearches runs the due searches the pace allows (timer).
func (s *Service) releaseSearches() {
	s.background(func(ctx context.Context) {
		var due []dueSearch
		err := s.do(ctx, CmdDrainSearch, func(ctx context.Context) (err error) {
			due, err = s.drainSearch(ctx)
			return err
		})
		s.warnErr("search queue", err)
		for _, e := range due {
			s.searchDue(ctx, e)
		}
	})
}

// dueSearch is a queue entry released for its first search.
type dueSearch struct {
	key    crdt.ItemKey
	ref    domain.ItemRef // the library item (movie, series, artist)
	reason string
}

// drainSearch takes the due entries the pace allows out of the queue and
// returns the ones to search; entries no longer wanted leave without a
// search (worker).
func (s *Service) drainSearch(ctx context.Context) ([]dueSearch, error) {
	now := s.clock.Now()
	room := s.room(now)
	var refs []dueSearch
	for room > 0 {
		due, err := s.d.Store.DueSearches(ctx, now, room)
		if err != nil || len(due) == 0 {
			return refs, err
		}
		for _, e := range due {
			due, wanted, err := s.searchTarget(ctx, e)
			if err != nil {
				return refs, err
			}
			if err := s.d.Store.DequeueSearch(ctx, e.ItemKey); err != nil {
				return refs, err
			}
			if wanted {
				refs = append(refs, due)
				s.released = append(s.released, now)
				room--
			}
		}
	}
	return refs, s.armSearch(ctx)
}

// room is how many searches the pace allows at now.
func (s *Service) room(now time.Time) int {
	s.forget(now)
	return s.d.Config().SearchesPerHour - len(s.released)
}

// nextSlot is when the pace allows the next search.
func (s *Service) nextSlot(now time.Time) time.Time {
	if s.room(now) > 0 {
		return now
	}
	return s.released[0].Add(paceWindow)
}

// forget drops releases older than the pace window.
func (s *Service) forget(now time.Time) {
	for len(s.released) > 0 && !s.released[0].Add(paceWindow).After(now) {
		s.released = s.released[1:]
	}
}

// searchTarget is the search of a queued entry, when its item is still
// wanted: present in the replicated state and in this library.
func (s *Service) searchTarget(ctx context.Context, e store.FedSearch) (dueSearch, bool, error) {
	k, err := crdt.ParseItemKey(e.ItemKey)
	if err != nil {
		return dueSearch{}, false, nil
	}
	it, err := loadItem(ctx, s.d.Store, k)
	if err != nil || !it.Present() {
		return dueSearch{}, false, err
	}
	obs, _, err := s.d.Store.Observed(ctx, e.ItemKey) // an unseen item has no library id
	if err != nil || obs.LocalID == 0 {
		return dueSearch{}, false, err
	}
	return dueSearch{key: k, ref: libraryRef(k.Kind(), obs.LocalID), reason: e.Reason}, true, nil
}

// libraryRef is the reference of a library item (movie, series, artist).
func libraryRef(kind domain.MediaKind, id int64) domain.ItemRef {
	variant := map[domain.MediaKind]string{domain.KindTV: domain.VariantSeries, domain.KindMusic: domain.VariantArtist}[kind]
	return domain.ItemRef{Kind: kind, ID: id, Variant: variant}
}

// Deferred reports whether a movie still waits in the federation's search
// queue, so the movie backlog leaves its first search to the federation.
func (s *Service) Deferred(ctx context.Context, item domain.ItemRef) bool {
	if !s.running() || item.Kind != domain.KindMovie {
		return false
	}
	obs, ok, err := s.d.Store.ObservedByLocal(ctx, string(domain.KindMovie), item.ID)
	if err != nil || !ok {
		return false
	}
	queued, err := s.d.Store.SearchQueued(ctx, obs.ItemKey)
	return err == nil && queued
}

func laterTime(a, b time.Time) time.Time { return slices.MaxFunc([]time.Time{a, b}, time.Time.Compare) }
