// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

func putObserved(t *testing.T, d *Deps, key string, localID int64, applyError string) {
	t.Helper()
	if err := d.Store.PutObserved(bg, store.FedObserved{ItemKey: key, LocalKind: "movie", LocalID: localID, ApplyError: applyError,
		Projection: "{}", Dots: "[]", Pending: "{}"}); err != nil {
		t.Fatal(err)
	}
}

func TestPeerHealthWithoutARecordFollowsTheLastSync(t *testing.T) {
	s, _ := statusNode(t)
	s.d.Health = &healthLog{}
	st, err := s.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if ee, ff := peerOf(st, "ee"), peerOf(st, "ff"); ee.Health != domain.HealthOK || ff.Health != domain.HealthDegraded {
		t.Fatalf("ee %s ff %s", ee.Health, ff.Health)
	}
}

func TestAPeerThatAcknowledgedEverythingDoesNotHoldCompaction(t *testing.T) {
	s, d := statusNode(t)
	if err := d.Store.SetVector(bg, "ee", store.FedVector{{Origin: s.node.origin, Kind: "movie"}: 2}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.CompactionHeldBy, []string{"ff", "gg"}) || peerOf(st, "ee").Lag != 0 {
		t.Fatalf("held by %v, ee %+v", st.CompactionHeldBy, peerOf(st, "ee"))
	}
}

func TestPendingCountsOnlyItemsTheLibraryCouldNotTake(t *testing.T) {
	s, d := statusNode(t)
	putObserved(t, d, "movie:tmdb:8", 8, "")
	putObserved(t, d, "movie:tmdb:9", 9, "")
	st, err := s.Status(bg)
	if err != nil || st.Pending != 1 {
		t.Fatalf("pending %d, %v", st.Pending, err)
	}
}

func TestAPageThatHoldsTheLastChangeHasNoNext(t *testing.T) {
	s, _ := statusNode(t)
	page, err := s.Changes(bg, "0", 2)
	if err != nil || len(page.Items) != 2 || page.Next != "" {
		t.Fatalf("%+v %v", page, err)
	}
	if _, err := s.Changes(bg, "-1", 2); err != ErrBadCursor {
		t.Fatalf("negative cursor: %v", err)
	}
}

func TestAHintOnlyChangeIsAnUpdate(t *testing.T) {
	s, d := statusNode(t)
	clock := d.Clock.(*manualClock)
	clock.fire(clock.Now().Add(time.Second))
	h, err := remoteWriter("ee~k1", 1_700_000_000_000).PutHint(mustKey(t, "movie:tmdb:1"), "", crdt.Hint{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoUsenet, Size: 1, Quality: "web-1080p", IndexerDef: "newznab@indexer.example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Merge(bg, "ee", []crdt.Delta{h}); err != nil {
		t.Fatal(err)
	}
	page, err := s.Changes(bg, "", 1)
	if err != nil || page.Items[0].Op != "update" {
		t.Fatalf("%+v %v", page, err)
	}
}

// A remote change is applied when the library holds its item with nothing
// waiting; an item seen but never added to the library shows its key.
func TestRemoteChangesAreAppliedOnlyForItemsTheLibraryHolds(t *testing.T) {
	s, d := statusNode(t)
	clock := d.Clock.(*manualClock)
	w := remoteWriter("ee~k1", 1_700_000_000_000)
	for _, k := range []string{"movie:tmdb:1", "movie:tmdb:2", "movie:tmdb:3"} {
		clock.fire(clock.Now().Add(time.Second))
		if _, err := s.Merge(bg, "ee", []crdt.Delta{mustSet(t, w, mustKey(t, k), "monitored", "false")}); err != nil {
			t.Fatal(err)
		}
	}
	s.d.Movies = &titledMovies{title: "The Matrix"}
	putObserved(t, d, "movie:tmdb:1", 7, "")
	putObserved(t, d, "movie:tmdb:2", 8, "metadata down")
	putObserved(t, d, "movie:tmdb:3", 0, "")
	page, err := s.Changes(bg, "", 3)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ChangeView{}
	for _, c := range page.Items {
		got[c.ItemKey] = c
	}
	if c := got["movie:tmdb:1"]; !c.Applied || c.Title != "The Matrix" {
		t.Fatalf("held %+v", c)
	}
	if c := got["movie:tmdb:2"]; c.Applied || c.Title != "The Matrix" {
		t.Fatalf("waiting %+v", c)
	}
	if c := got["movie:tmdb:3"]; c.Applied || c.Title != "movie:tmdb:3" {
		t.Fatalf("not in the library %+v", c)
	}
}

func TestAnUntitledLibraryItemShowsItsKey(t *testing.T) {
	s, d := statusNode(t)
	s.d.Movies = &titledMovies{}
	putObserved(t, d, "movie:tmdb:1", 7, "")
	if got, err := s.title(bg, "movie:tmdb:1"); err != nil || got != "movie:tmdb:1" {
		t.Fatalf("title %q, %v", got, err)
	}
}

func transferAt(t *testing.T, d *Deps, id, key, state string, done int64, elapsed time.Duration) {
	t.Helper()
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if err := d.Store.PutTransfer(bg, store.FedTransfer{ClientID: id, ItemKey: key, Peer: "ee", Category: "movies",
		Folder: "/x", State: "downloading", Size: 1000, CreatedAt: at, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.SetTransferProgress(bg, id, store.FedProgress{State: state, Done: done, At: at.Add(elapsed)}); err != nil {
		t.Fatal(err)
	}
}

func TestTransferRatesAndTitles(t *testing.T) {
	s, d := statusNode(t)
	s.d.Movies = &titledMovies{title: "The Matrix"}
	putObserved(t, d, "movie:tmdb:1", 7, "")
	transferAt(t, d, "just-started", "movie:tmdb:1", "downloading", 300, 0)
	transferAt(t, d, "one-second", "movie:tmdb:1", "downloading", 400, time.Second)
	transferAt(t, d, "finished", "movie:tmdb:1", "completed", 1000, 4*time.Second)
	ts, err := s.Transfers(bg)
	if err != nil || len(ts) != 3 {
		t.Fatalf("%+v %v", ts, err)
	}
	rates := map[int64]int64{}
	for _, tr := range ts {
		if tr.Title != "The Matrix" {
			t.Fatalf("title %+v", tr)
		}
		rates[tr.Done] = tr.Rate
	}
	if rates[300] != 0 || rates[400] != 400 || rates[1000] != 0 {
		t.Fatalf("rates by done %v", rates)
	}
}
