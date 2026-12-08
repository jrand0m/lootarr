// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// A stored answer sends no query: it needs no query-limit slot, and its
// progress line says when it was stored.
func TestGatherStoredAnswers(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	inner := &fakeIndexer{rels: []domain.Release{{ID: "r1", Title: "Film.2010.1080p.BluRay-G", Protocol: domain.ProtoTorrent}}}
	cached := nice.Indexer{Indexer: inner, Key: "ix", Store: &nice.Memory{}, Settings: nice.Defaults, Now: func() time.Time { return now }}
	e.svc.d.Indexers = func() []Indexer {
		return []Indexer{{Key: "ix", Impl: cached, Limit: Limit{Queries: 1, Per: time.Hour}}}
	}
	var first progressRows
	if sum, _ := e.svc.Interactive(ctx, 1, &first); sum.Skipped != 0 || inner.searches != 1 || first.last("ix").CachedAt != nil {
		t.Fatalf("first search: %+v, %d queries, %+v", sum, inner.searches, first.last("ix"))
	}
	var again progressRows
	sum, _ := e.svc.Interactive(ctx, 1, &again)
	got := again.last("ix")
	if sum.Skipped != 0 || sum.Releases != 1 || inner.searches != 1 || got.State != SourceOK || got.CachedAt == nil || !got.CachedAt.Equal(now) {
		t.Fatalf("stored answer: %+v, %d queries, %+v", sum, inner.searches, got)
	}
	var fresh progressRows
	if sum, _ := e.svc.Interactive(nice.WithFresh(ctx, true), 1, &fresh); sum.Skipped != 1 || inner.searches != 1 {
		t.Errorf("a fresh search needs a query-limit slot: %+v, %d queries", sum, inner.searches)
	}
}

// A queued search uses kept answers; one queued after a failure asks anew.
func TestQueuedSearchesAndFreshOnes(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	inner := &fakeIndexer{rels: []domain.Release{{ID: "r1", Title: "Film.2010.1080p.BluRay-G", Protocol: domain.ProtoTorrent}}}
	cached := nice.Indexer{Indexer: inner, Key: "ix", Store: &nice.Memory{}, Settings: nice.Defaults, Now: func() time.Time { return now }}
	e.svc.d.Indexers = func() []Indexer { return []Indexer{{Key: "ix", Impl: cached}} }
	e.svc.Request(ctx, 1)
	e.svc.Wait()
	e.svc.Request(ctx, 1)
	e.svc.Wait()
	if inner.searches != 1 {
		t.Fatalf("a queued repeat asked again: %d", inner.searches)
	}
	e.svc.RequestFresh(ctx, 1)
	e.svc.Wait()
	if inner.searches != 2 {
		t.Fatalf("a fresh search used kept answers: %d", inner.searches)
	}
}
