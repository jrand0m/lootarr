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

// relayNode is "sa" between two scripted peers: ee shares movies and music,
// c shares music only.
func relayNode(t *testing.T) (*Service, *Deps, *fakePeer, *fakePeer) {
	t.Helper()
	ee, c := newFakePeerAs(t, "ee", domain.KindMovie, domain.KindMusic), newFakePeerAs(t, "c", domain.KindMusic)
	cfg := withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie, domain.KindMusic), "c", domain.KindMusic)
	for id, fp := range map[string]*fakePeer{"ee": ee, "c": c} {
		pe := cfg.Peers[id]
		pe.URL, pe.InsecureLan = fp.srv.URL, true
		cfg.Peers[id] = pe
	}
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return ee.srv.Client() } })
	greeted(t, d, "ee", "c")
	return s, d, ee, c
}

// greeted records that peers said hello in this node's mode.
func greeted(t *testing.T, d *Deps, peers ...string) {
	t.Helper()
	for _, id := range peers {
		if err := d.Store.PutPeer(bg, store.FedPeer{NodeID: id, Mode: "observed-remove", Kinds: "[]"}); err != nil {
			t.Fatal(err)
		}
	}
}

// afterPushDelay fires the push timer and waits for the pushes.
func afterPushDelay(s *Service, d *Deps) {
	clock := d.Clock.(*manualClock)
	clock.fire(clock.Now().Add(time.Minute))
	s.Settle()
}

const musicKey = "music:mb:0a1b2c3d-0000-4000-8000-000000000001"

func TestAChangeFromOnePeerIsRelayedToTheOthersButNotBack(t *testing.T) {
	s, d, ee, c := relayNode(t)
	add := remoteWriter("c", 1).Add(mustKey(t, musicKey))
	if _, err := s.Merge(bg, "c", []crdt.Delta{add}); err != nil {
		t.Fatal(err)
	}
	afterPushDelay(s, d)
	if got := ee.pushedDots(); !slices.Equal(got, []crdt.Dot{add.Dot}) {
		t.Fatalf("relayed to ee: %v", got)
	}
	if c.requests() != "" {
		t.Fatalf("sent back to its origin: %s", c.requests())
	}
}

func TestARelayedChangeGoesNeitherBackToItsSenderNorToAPeerNotSharingItsKind(t *testing.T) {
	s, d, ee, c := relayNode(t)
	x := remoteWriter("x", 1)
	film, song := x.Add(mustKey(t, "movie:tmdb:603")), x.Add(mustKey(t, musicKey))
	if _, err := s.Merge(bg, "ee", []crdt.Delta{film, song}); err != nil {
		t.Fatal(err)
	}
	afterPushDelay(s, d)
	if ee.requests() != "" {
		t.Fatalf("sent back to the peer it came from: %s", ee.requests())
	}
	if got := c.pushedDots(); !slices.Equal(got, []crdt.Dot{song.Dot}) {
		t.Fatalf("relayed to c: %v", got)
	}
}

func TestNoStoreOfAPeerGetsItsChangesBack(t *testing.T) {
	s, d, ee, c := relayNode(t)
	earlier, current := remoteWriter("c~k0", 1), remoteWriter("c~k1", 2)
	ds := []crdt.Delta{earlier.Add(mustKey(t, musicKey)), current.Add(mustKey(t, musicKey))}
	if _, err := s.Merge(bg, "ee", ds); err != nil {
		t.Fatal(err)
	}
	afterPushDelay(s, d)
	if c.requests() != "" {
		t.Fatalf("c got its own changes back: %s", c.requests())
	}
	if ee.requests() != "" {
		t.Fatalf("sent back to the peer it came from: %s", ee.requests())
	}
}

func TestNothingIsRelayedToAPeerThatAcknowledgedIt(t *testing.T) {
	s, d, ee, _ := relayNode(t)
	add := remoteWriter("c", 1).Add(mustKey(t, musicKey))
	if err := d.Store.SetVector(bg, "ee", store.FedVector{{Origin: "c", Kind: "music"}: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Merge(bg, "c", []crdt.Delta{add}); err != nil {
		t.Fatal(err)
	}
	afterPushDelay(s, d)
	if ee.requests() != "" {
		t.Fatalf("relayed what ee had: %s", ee.requests())
	}
}

func TestAMergeThatBringsNothingNewArmsNoPush(t *testing.T) {
	s, d, _, _ := relayNode(t)
	add := remoteWriter("c", 1).Add(mustKey(t, musicKey))
	if _, err := s.Merge(bg, "c", []crdt.Delta{add}); err != nil {
		t.Fatal(err)
	}
	afterPushDelay(s, d)
	if _, err := s.Merge(bg, "c", []crdt.Delta{add}); err != nil {
		t.Fatal(err)
	}
	if armed := d.Clock.(*manualClock).armed(); len(armed) != 0 {
		t.Fatalf("timers armed for nothing: %v", armed)
	}
}

func TestASenderIsKnownToHoldOnlyWhatContinuesItsAcknowledgementWithoutAGap(t *testing.T) {
	c := crdt.Stream{Origin: "c", Kind: domain.KindMusic}
	x := crdt.Stream{Origin: "x", Kind: domain.KindMusic}
	dot := func(s crdt.Stream, n uint64) crdt.Delta { return crdt.Delta{Dot: crdt.Dot{Stream: s, Counter: n}} }
	got := sentVector(crdt.VersionVector{c: 1}, []crdt.Delta{dot(c, 2), dot(c, 3), dot(c, 5), dot(x, 2), dot(c, 2)})
	if len(got) != 1 || got[c] != 3 {
		t.Fatalf("held %v", got)
	}
}
