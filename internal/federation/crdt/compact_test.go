// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func removedItem() Item {
	it := NewItem(movie603)
	it.Adds[dot("sa", 1)] = stamp(1, "sa")
	it.Adds[dot("ee", 2)] = stamp(2, "ee")
	it.Removed[dot("sa", 1)] = struct{}{}
	it.Removed[dot("ee", 2)] = struct{}{}
	it.Fields["monitored"] = reg("false", stamp(3, "sa"))
	return it
}

func TestCompactDropsRemovedTagsEveryPeerAcknowledged(t *testing.T) {
	seen := VersionVector{dot("sa", 1).Stream: 5, dot("ee", 1).Stream: 5}
	acked := []VersionVector{
		{dot("sa", 1).Stream: 1, dot("ee", 1).Stream: 2},
		{dot("sa", 1).Stream: 3, dot("ee", 1).Stream: 1},
	}
	got := Compact(removedItem(), seen, acked)
	want := removedItem()
	delete(want.Adds, dot("sa", 1))
	delete(want.Removed, dot("sa", 1))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Compact = %+v", got)
	}
	if got.Present() {
		t.Fatal("compaction made a removed item present")
	}
}

func TestCompactWaitsForThisNodesOwnVector(t *testing.T) {
	// A removal can arrive before the add it removes; until this node has
	// seen the add, the tombstone must stay.
	acked := []VersionVector{{dot("sa", 1).Stream: 9, dot("ee", 1).Stream: 9}}
	got := Compact(removedItem(), VersionVector{dot("ee", 1).Stream: 9}, acked)
	if _, ok := got.Removed[dot("sa", 1)]; !ok {
		t.Fatalf("tombstone of an unseen tag dropped: %v", got.Removed)
	}
	if _, ok := got.Removed[dot("ee", 2)]; ok {
		t.Fatalf("acknowledged tombstone kept: %v", got.Removed)
	}
}

func TestCompactWithoutPeersUsesOnlyTheOwnVector(t *testing.T) {
	got := Compact(removedItem(), VersionVector{dot("sa", 1).Stream: 1, dot("ee", 1).Stream: 2}, nil)
	if len(got.Adds) != 0 || len(got.Removed) != 0 || len(got.Fields) != 1 {
		t.Fatalf("Compact = %+v", got)
	}
}

func TestCompactKeepsLiveAddsAndInputs(t *testing.T) {
	it := removedItem()
	it.Adds[dot("ef", 1)] = stamp(4, "ef")
	all := VersionVector{dot("sa", 1).Stream: 9, dot("ee", 1).Stream: 9, dot("ef", 1).Stream: 9}
	got := Compact(it, all, []VersionVector{all})
	if len(got.Adds) != 1 || !got.Present() || len(it.Adds) != 3 {
		t.Fatalf("Compact = %+v, input %+v", got, it)
	}
}

func TestCompactNeverChangesObservableState(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for range 2000 {
		it := randomItem(r)
		got := Compact(it, randomVector(r), []VersionVector{randomVector(r), randomVector(r)})
		if got.Present() != it.Present() || !reflect.DeepEqual(got.Fields, it.Fields) || !reflect.DeepEqual(got.Hints, it.Hints) {
			t.Fatalf("Compact changed what is observable:\n%+v\n%+v", it, got)
		}
	}
}
