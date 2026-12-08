// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func searched(t *testing.T, e *env, id int64) bool {
	t.Helper()
	st, err := e.st.Searches().State(ctx, domain.ItemRef{Kind: domain.KindMovie, ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return st.LastSearched != nil
}

func TestBacklogLeavesDeferredMoviesAlone(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	e.svc.d.Now = func() time.Time { return now }
	deferred := true
	e.svc.d.Deferred = func(_ context.Context, ref domain.ItemRef) bool { return deferred && ref == film.Ref() }
	if err := e.svc.Backlog(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if e.ix.searches != 0 || searched(t, e, film.ID) {
		t.Fatalf("a deferred movie was searched: %d", e.ix.searches)
	}
	deferred = false
	if err := e.svc.Backlog(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if e.ix.searches != 1 || !searched(t, e, film.ID) {
		t.Fatalf("released movie not searched: %d", e.ix.searches)
	}
}

func TestDeferredMoviesDoNotUseTheBacklogBudget(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	e.svc.d.Now = func() time.Time { return now }
	last := int64(BacklogBudget + 1)
	for id := int64(2); id <= last; id++ {
		m := film
		m.ID, m.TMDBID = id, 100+id
		e.mv.m[id] = m
	}
	if err := e.svc.Rebuild(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.d.Deferred = func(_ context.Context, ref domain.ItemRef) bool { return ref.ID == film.ID }
	if err := e.svc.Backlog(ctx); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	if searched(t, e, film.ID) || !searched(t, e, last) || e.ix.searches != BacklogBudget {
		t.Fatalf("deferred searched %v, last searched %v, searches %d", searched(t, e, film.ID), searched(t, e, last), e.ix.searches)
	}
}
