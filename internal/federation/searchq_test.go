// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// replicated makes key a present replicated item that is in the library
// under localID.
func replicated(t *testing.T, s *Service, d *Deps, key string, localID int64) crdt.ItemKey {
	t.Helper()
	k := mustKey(t, key)
	if _, err := s.mergeLocalForTest(remoteWriter("ee", 1_700_000_000_000).Add(k)); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.PutObserved(bg, store.FedObserved{ItemKey: key, LocalKind: string(k.Kind()), LocalID: localID, Projection: "{}"}); err != nil {
		t.Fatal(err)
	}
	return k
}

func queue(t *testing.T, s *Service, k crdt.ItemKey) {
	t.Helper()
	if err := s.do(bg, CmdEnqueueSearch, func(ctx context.Context) error { return s.queueSearch(ctx, k, reasonHintWait) }); err != nil {
		t.Fatal(err)
	}
}

func searchingNode(t *testing.T, cfg config.Federation) (*Service, *Deps, *searchLog) {
	t.Helper()
	l := &searchLog{}
	s, d := started(t, cfg, func(d *Deps) { d.Search = l })
	return s, d, l
}

func TestAReplicatedAddIsSearchedAfterTheHintWait(t *testing.T) {
	s, d, l := searchingNode(t, nodeConfig("sa"))
	clock := d.Clock.(*manualClock)
	if len(clock.armed()) != 0 {
		t.Fatal("a timer armed for an empty queue")
	}
	k := replicated(t, s, d, "movie:tmdb:603", 7)
	queue(t, s, k)
	due := clock.Now().Add(10 * time.Minute)
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(due) {
		t.Fatalf("timers %v, want one at %v", armed, due)
	}
	clock.fire(due.Add(-time.Second))
	if len(l.searched()) != 0 {
		t.Fatal("searched before the hint wait")
	}
	clock.fire(due)
	s.Settle()
	if got := l.searched(); len(got) != 1 || got[0] != (domain.ItemRef{Kind: domain.KindMovie, ID: 7}) {
		t.Fatalf("searched %v", got)
	}
	if q, _ := d.Store.SearchQueued(bg, k.String()); q || len(clock.armed()) != 0 {
		t.Fatalf("entry or timer left: %v %v", q, clock.armed())
	}
}

func TestOneTimerIsArmedAtTheEarliestDueTime(t *testing.T) {
	s, d, _ := searchingNode(t, nodeConfig("sa"))
	clock := d.Clock.(*manualClock)
	first := clock.Now().Add(10 * time.Minute)
	queue(t, s, replicated(t, s, d, "tv:tmdb:1399", 3))
	clock.mu.Lock()
	clock.now = clock.now.Add(time.Minute)
	clock.mu.Unlock()
	queue(t, s, replicated(t, s, d, "music:mb:"+artistMB, 4))
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(first) {
		t.Fatalf("timers %v", armed)
	}
}

func TestSearchesAreReleasedWithinTheHourlyPace(t *testing.T) {
	cfg := nodeConfig("sa")
	cfg.SearchesPerHour = 2
	s, d, l := searchingNode(t, cfg)
	clock := d.Clock.(*manualClock)
	start := clock.Now()
	queue(t, s, replicated(t, s, d, "movie:tmdb:1", 1))
	queue(t, s, replicated(t, s, d, "tv:tmdb:2", 2))
	queue(t, s, replicated(t, s, d, "music:mb:"+artistMB, 3))
	due := start.Add(10 * time.Minute)
	clock.fire(due)
	s.Settle()
	got := l.searched()
	if len(got) != 2 || got[0].Kind != domain.KindMovie || got[1] != (domain.ItemRef{Kind: domain.KindMusic, ID: 3, Variant: domain.VariantArtist}) {
		t.Fatalf("first hour %v", got)
	}
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(due.Add(time.Hour)) {
		t.Fatalf("next slot %v", armed)
	}
	clock.fire(due.Add(time.Hour))
	s.Settle()
	if got = l.searched(); len(got) != 3 || got[2] != (domain.ItemRef{Kind: domain.KindTV, ID: 2, Variant: domain.VariantSeries}) {
		t.Fatalf("after an hour %v", got)
	}
}

func TestAnItemNoLongerWantedLeavesTheQueueWithoutASearch(t *testing.T) {
	s, d, l := searchingNode(t, nodeConfig("sa"))
	clock := d.Clock.(*manualClock)
	removed := replicated(t, s, d, "movie:tmdb:603", 7)
	queue(t, s, removed)
	gone := mustKey(t, "movie:tmdb:604")
	queue(t, s, gone) // never in the library
	it, _ := storedItem(t, d, removed.String())
	var dots []crdt.Dot
	for dot := range it.Adds {
		dots = append(dots, dot)
	}
	rm, _ := remoteWriter("ff", 1_700_000_000_001).Remove(removed, dots)
	if _, err := s.mergeLocalForTest(rm); err != nil {
		t.Fatal(err)
	}
	clock.fire(clock.Now().Add(time.Hour))
	s.Settle()
	if len(l.searched()) != 0 {
		t.Fatalf("searched %v", l.searched())
	}
	for _, k := range []crdt.ItemKey{removed, gone} {
		if q, _ := d.Store.SearchQueued(bg, k.String()); q {
			t.Fatalf("%s still queued", k)
		}
	}
}

func TestTheQueueSurvivesARestart(t *testing.T) {
	st := testkit.Store(t).Federation()
	l := &searchLog{}
	clock := &manualClock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	cfg := nodeConfig("sa")
	d := Deps{Config: func() config.Federation { return cfg }, Store: st, Bus: &testkit.Recorder{}, Health: &healthLog{},
		Clock: clock, Search: l, Log: quietLog()}
	first := New(d)
	if err := first.Start(bg); err != nil {
		t.Fatal(err)
	}
	queue(t, first, replicated(t, first, &d, "movie:tmdb:603", 7))
	first.Stop()
	clock.timers = nil
	again := New(d)
	if err := again.Start(bg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(again.Stop)
	due := clock.Now().Add(10 * time.Minute)
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(due) {
		t.Fatalf("timers after restart %v", armed)
	}
	clock.fire(due)
	again.Settle()
	if len(l.searched()) != 1 {
		t.Fatalf("searched %v", l.searched())
	}
}

func TestDeferredWhileAMovieWaitsInTheQueue(t *testing.T) {
	s, d, _ := searchingNode(t, nodeConfig("sa"))
	k := replicated(t, s, d, "movie:tmdb:603", 7)
	movie := domain.ItemRef{Kind: domain.KindMovie, ID: 7}
	if s.Deferred(bg, movie) {
		t.Fatal("deferred before it was queued")
	}
	queue(t, s, k)
	if !s.Deferred(bg, movie) || s.Deferred(bg, domain.ItemRef{Kind: domain.KindMovie, ID: 8}) {
		t.Fatal("deferral does not follow the queue")
	}
	s.Stop()
	if s.Deferred(bg, movie) {
		t.Fatal("a stopped federation defers nothing")
	}
}
