// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestBacklogForgetsOnlyQueriesOlderThanTheLogKeeps(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	e.svc.d.Now = func() time.Time { return now }
	e.svc.index.Remove(film.ID)
	_ = e.st.Searches().RecordQuery(ctx, "ix", now.Add(-2*QueryLogKeep))
	_ = e.st.Searches().RecordQuery(ctx, "ix", now.Add(-QueryLogKeep/2))
	if err := e.svc.Backlog(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := e.st.Searches().Queries(ctx, "ix", now.Add(-3*QueryLogKeep)); n != 1 {
		t.Fatalf("the recent query must stay and the old one go: %d left", n)
	}
}

func TestAGrabRefreshesTheWantedIndexOnlyWhenItWorked(t *testing.T) {
	e := newEnv(t)
	d := Decided{Release: rel("Example.Movie.2021.1080p.WEB-DL-X", 1, 1)}
	delete(e.mv.m, film.ID) // the movie is gone: a refresh drops it from the index
	e.q.err = errors.New("queue down")
	if _, err := e.svc.grab(ctx, film, d, domain.OriginAutomatic, false, ""); err == nil {
		t.Fatal("the failed grab reports its error")
	}
	if e.svc.index.Len() != 1 {
		t.Fatal("a failed grab changed the index")
	}
	e.q.err = nil
	if _, err := e.svc.grab(ctx, film, d, domain.OriginAutomatic, false, ""); err != nil {
		t.Fatal(err)
	}
	if e.svc.index.Len() != 0 {
		t.Fatal("a grab leaves the index stale")
	}
}

func TestOnlyAStoreWithAQueryLogCanLimitIndexers(t *testing.T) {
	now := func() time.Time { return time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) }
	if QueryAllow(struct{}{}, now) != nil {
		t.Fatal("a store without a query log limits nothing")
	}
	allow := QueryAllow(testkit.Store(t).Searches(), now)
	if allow == nil {
		t.Fatal("a store with a query log limits indexers")
	}
	ix := Indexer{Key: "ix", Limit: Limit{Queries: 1, Per: time.Hour}}
	if err := allow(ctx, ix); err != nil {
		t.Fatal(err)
	}
	if err := allow(ctx, ix); err == nil {
		t.Fatal("the second query within the hour is over the limit")
	}
}

func TestAShortLimitIsUsedAsGivenAndAMissingOneFallsBack(t *testing.T) {
	d := magnetNoMetadata(time.Second)
	if _, ok := StallVerdict(d, stallNow, StallLimits{Metadata: time.Nanosecond}); !ok {
		t.Fatal("a one nanosecond limit is a limit")
	}
	if _, ok := StallVerdict(d, stallNow, StallLimits{}); ok {
		t.Fatal("no limit falls back to the default")
	}
}

// brokenQueue lists qualities and fails at the same time.
type brokenQueue struct{ *fakeQueue }

func (brokenQueue) QueuedQualities(context.Context, domain.ItemRef) ([]string, error) {
	return []string{"weird"}, errors.New("queue unreadable")
}

func TestAnUnreadableQueueIsNeverTakenForABetterRelease(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Queue = brokenQueue{e.q}
	better, err := e.svc.queuedEqualOrBetter(ctx, film, mustProfile(t), rel("Example.Movie.2021.1080p.WEB-DL-X", 1, 1))
	if better || err == nil {
		t.Fatalf("%v %v", better, err)
	}
}
