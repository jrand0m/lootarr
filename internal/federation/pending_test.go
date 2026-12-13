// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
)

// flakyMovies is the fake movie library whose reads fail on demand: every
// read, or only the one of movie only.
type flakyMovies struct {
	*fedtest.Movies
	fail atomic.Bool
	only atomic.Int64
}

func (m *flakyMovies) Get(ctx context.Context, id int64) (domain.Movie, error) {
	if m.fail.Load() || m.only.Load() == id {
		return domain.Movie{}, errors.New("database is locked")
	}
	return m.Movies.Get(ctx, id)
}

// Add fails like Get while fail is set.
func (m *flakyMovies) Add(ctx context.Context, req movies.AddRequest) (domain.Movie, bool, error) {
	if m.fail.Load() {
		return domain.Movie{}, false, errors.New("database is locked")
	}
	return m.Movies.Add(ctx, req)
}

func TestTheReconcileScanLeavesAReplicatedItemNotYetHereToTheSync(t *testing.T) {
	n := newNode(t, nil)
	flaky := &flakyMovies{Movies: n.lib.Movies()}
	n.movies = flaky
	n.start()
	flaky.fail.Store(true)
	remoteMovie(n, map[string]string{"monitored": "true"})
	if o := observed(t, n, movie); o.ApplyError == "" || o.LocalID != 0 {
		t.Fatalf("the failed add is not pending: %+v", o)
	}
	flaky.fail.Store(false)
	if err := n.s.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.lib.Movies().ByTMDB(603); ok {
		t.Fatal("the scan of this library applied an item it does not hold")
	}
	if err := n.s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatal("the sync retries the add")
	}
}

func TestALibraryReadFailureDuringAMergeIsRetriedOnTheNextSync(t *testing.T) {
	n := newNode(t, nil)
	flaky := &flakyMovies{Movies: n.lib.Movies()}
	n.movies = flaky
	n.start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.deliver()
	flaky.fail.Store(true)
	n.receive(n.set("ee", movie, "monitored", "false"))
	if o := observed(t, n, movie); o.ApplyError == "" {
		t.Fatalf("the failed item is not pending: %+v", o)
	}
	flaky.fail.Store(false)
	if err := n.s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if m, _ := n.lib.Movies().ByTMDB(603); m.Monitored {
		t.Fatal("the change was not applied on the next sync")
	}
	if o := observed(t, n, movie); o.ApplyError != "" {
		t.Fatalf("still pending after the retry: %+v", o)
	}
}

func TestAnItemThatStillFailsDoesNotHoldBackTheOthers(t *testing.T) {
	n := newNode(t, nil)
	flaky := &flakyMovies{Movies: n.lib.Movies()}
	n.movies = flaky
	n.start()
	const other = "movie:tmdb:604"
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.receive(n.from("ee").Add(key2(t, other)), n.set("ee", other, "monitored", "true"))
	n.deliver()
	flaky.fail.Store(true)
	n.receive(n.set("ee", movie, "monitored", "false"), n.set("ee", other, "monitored", "false"))
	first, _ := n.lib.Movies().ByTMDB(603)
	flaky.fail.Store(false)
	flaky.only.Store(first.ID)
	if err := n.s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if m, _ := n.lib.Movies().ByTMDB(604); m.Monitored {
		t.Fatal("a failing item held back the retry of the next one")
	}
	if o := observed(t, n, movie); o.ApplyError == "" {
		t.Fatalf("the still failing item left the pending ones: %+v", o)
	}
}
