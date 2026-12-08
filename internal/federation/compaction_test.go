// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// removedMovie is "sa" sharing movies with ee and ff and music with c,
// holding a movie ee added and removed (ee/movie 1 and 2).
func removedMovie(t *testing.T) (*Service, *Deps, *crdt.Writer) {
	t.Helper()
	cfg := withPeer(withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie), "c", domain.KindMusic), "ff", domain.KindMovie)
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return offline{} } })
	ee := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	add := ee.Add(k)
	rm, _ := ee.Remove(k, []crdt.Dot{add.Dot})
	if _, err := s.Merge(bg, "ee", []crdt.Delta{add, rm}); err != nil {
		t.Fatal(err)
	}
	return s, d, ee
}

func dumpOf(t *testing.T, d *Deps) string {
	t.Helper()
	rows, err := d.Store.Items(bg, "", "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	var items []crdt.Item
	for _, r := range rows {
		it, _ := storedItem(t, d, r.Key)
		items = append(items, it)
	}
	return string(crdt.Dump(items))
}

var eeMovieStream = store.FedStream{Origin: "ee", Kind: "movie"}

func TestTombstonesStayWhileAPeerSharingTheKindHasNotAcknowledged(t *testing.T) {
	s, d, _ := removedMovie(t)
	if err := s.Compact(bg); err != nil {
		t.Fatal(err)
	}
	if it, _ := storedItem(t, d, "movie:tmdb:603"); len(it.Removed) != 1 {
		t.Fatalf("compacted while ff had not seen the removal: %+v", it)
	}
	if floor, _ := d.Store.Floor(bg); len(floor) != 0 {
		t.Fatalf("floor %v", floor)
	}
}

func TestForgettingTheLastHoldoutCompactsWithoutChangingTheState(t *testing.T) {
	s, d, _ := removedMovie(t)
	before := dumpOf(t, d)
	if err := s.Forget(bg, "ff"); err != nil {
		t.Fatal(err)
	}
	if it, _ := storedItem(t, d, "movie:tmdb:603"); len(it.Removed) != 0 || len(it.Adds) != 0 {
		t.Fatalf("not compacted: %+v", it)
	}
	if floor, _ := d.Store.Floor(bg); floor[eeMovieStream] != 2 {
		t.Fatalf("floor %v", floor)
	}
	if rows, _ := d.Store.ChangesAfter(bg, nil, nil, 100); len(rows) != 0 {
		t.Fatalf("log rows kept: %d", len(rows))
	}
	if after := dumpOf(t, d); after != before {
		t.Fatalf("compaction changed the state:\n%s\n%s", before, after)
	}
	if row := peerRowOf(t, d, "ff"); !row.Forgotten {
		t.Fatalf("peer row %+v", row)
	}
}

func TestAForgottenPeerReturningWithOldAddsDoesNotResurrectTheItem(t *testing.T) {
	s, d, ee := removedMovie(t)
	if err := s.Forget(bg, "ff"); err != nil {
		t.Fatal(err)
	}
	k := mustKey(t, "movie:tmdb:603")
	old := crdt.Delta{Dot: crdt.Dot{Stream: crdt.Stream{Origin: "ee", Kind: domain.KindMovie}, Counter: 1},
		Stamp: crdt.HLC{Wall: 1_700_000_000_000, Node: "ee"}, Item: crdt.NewItem(k)}
	old.Item.Adds[old.Dot] = old.Stamp
	if _, err := s.Merge(bg, "ff", []crdt.Delta{old, mustSet(t, ee, k, "monitored", "true")}); err != nil {
		t.Fatal(err)
	}
	if it, _ := storedItem(t, d, k.String()); it.Present() {
		t.Fatalf("resurrected: %+v", it)
	}
	resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/hello", "ff", "token-ff",
		`{"node":"ff","protocol":"1.0","mode":"observed-remove","kinds":["movie"],"vector":{}}`)
	if resp.StatusCode != http.StatusOK || peerRowOf(t, d, "ff").Forgotten {
		t.Fatalf("a hello did not bring the forgotten peer back: %d", resp.StatusCode)
	}
}

// offline is a network that reaches no peer.
type offline struct{}

func (offline) Do(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }

func TestASyncRoundCompactsAndAPeerHoldsBackOnlyItsOwnKinds(t *testing.T) {
	s, d, _ := removedMovie(t)
	if err := d.Store.SetVector(bg, "ff", store.FedVector{eeMovieStream: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncAll(bg); err != nil { // c shares no movies: it does not hold them back
		t.Fatal(err)
	}
	if it, _ := storedItem(t, d, "movie:tmdb:603"); len(it.Removed) != 0 {
		t.Fatalf("the sync round did not compact: %+v", it)
	}
}
