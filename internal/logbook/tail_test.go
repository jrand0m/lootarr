// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"errors"
	"testing"
)

func TestTailWithoutSubscribersDoesNothing(t *testing.T) {
	var tl tails
	l := &Line{Message: "x"}
	// Zero allocations also rules out a started goroutine, without reading the
	// process-wide goroutine count other tests' leftovers can change.
	if n := testing.AllocsPerRun(100, func() { tl.publish(l) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	if tl.active() {
		t.Fatal("work without a tail")
	}
}

func TestTailDeliversMatchingLines(t *testing.T) {
	var tl tails
	a, err := tl.subscribe(Filter{MinLevel: Warn})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := tl.subscribe(Filter{Module: "queue"})
	if !tl.active() {
		t.Fatal("not active")
	}
	tl.publish(&Line{Level: Error, Module: "queue", Message: "both"})
	tl.publish(&Line{Level: Info, Module: "queue", Message: "b only"})
	tl.publish(&Line{Level: Warn, Module: "store", Message: "a only"})
	if got := (<-a.C).Message + "," + (<-a.C).Message; got != "both,a only" {
		t.Fatal(got)
	}
	if got := (<-b.C).Message + "," + (<-b.C).Message; got != "both,b only" {
		t.Fatal(got)
	}
	a.Close()
	b.Close()
	b.Close()
	if tl.active() {
		t.Fatal("still active after close")
	}
}

func TestTailCountsWhatAFullSubscriberMissed(t *testing.T) {
	var tl tails
	s, _ := tl.subscribe(Filter{})
	defer s.Close()
	for range TailBuffer + 37 {
		tl.publish(&Line{})
	}
	if len(s.C) != TailBuffer {
		t.Fatalf("buffered %d", len(s.C))
	}
	if d := s.TakeDropped(); d != 37 {
		t.Fatalf("dropped %d", d)
	}
	if d := s.TakeDropped(); d != 0 {
		t.Fatal("gap reported twice")
	}
}

func TestTailRefusesANinthSubscriber(t *testing.T) {
	var tl tails
	var subs []*Sub
	for range MaxTails {
		s, err := tl.subscribe(Filter{})
		if err != nil {
			t.Fatal(err)
		}
		subs = append(subs, s)
	}
	if _, err := tl.subscribe(Filter{}); !errors.Is(err, ErrTooManyTails) {
		t.Fatal(err)
	}
	subs[0].Close()
	if _, err := tl.subscribe(Filter{}); err != nil {
		t.Fatal("a freed slot is refused")
	}
}
