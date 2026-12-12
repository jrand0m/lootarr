// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"strconv"
	"strings"
	"testing"
)

func fill(r *ring, n int, mk func(i int) *Line) {
	for i := range n {
		r.append(mk(i))
	}
}

func TestRingKeepsTheNewestLinesByCount(t *testing.T) {
	r := newRing(10000, RecentBytes)
	fill(r, 12000, func(i int) *Line { return &Line{Message: strconv.Itoa(i)} })
	lines, dropped, next := r.read(Filter{})
	if len(lines) != 10000 || lines[0].Message != "2000" || lines[9999].Message != "11999" || next != 12000 || dropped != 2000 {
		t.Fatalf("len %d first %s next %d dropped %d", len(lines), lines[0].Message, next, dropped)
	}
	for i := 1; i < len(lines); i++ {
		if lines[i].Seq != lines[i-1].Seq+1 {
			t.Fatal("sequence not strictly increasing")
		}
	}
	if r.bytes > RecentBytes {
		t.Fatalf("bytes %d", r.bytes)
	}
}

func TestRingKeepsWithinItsByteCap(t *testing.T) {
	r := newRing(10000, RecentBytes)
	body := strings.Repeat("x", 4096)
	fill(r, 2000, func(int) *Line { return &Line{Message: body} })
	lines, _, _ := r.read(Filter{})
	per := Cost(&Line{Message: body})
	if want := RecentBytes / per; len(lines) != want || r.bytes > RecentBytes || r.bytes != want*per {
		t.Fatalf("kept %d lines (%d bytes), want %d", len(lines), r.bytes, want)
	}
	r.append(&Line{Message: strings.Repeat("y", 8<<20)})
	if lines, _, _ := r.read(Filter{}); len(lines) != 1 {
		t.Fatalf("an oversized line keeps %d lines", len(lines))
	}
}

func TestRingReadFilters(t *testing.T) {
	r := newRing(1000, RecentBytes)
	fill(r, 30, func(i int) *Line {
		return &Line{Level: Level(i % 4), Module: []string{"queue", "store", "server"}[i%3], Message: "line " + strconv.Itoa(i)}
	})
	lines, dropped, next := r.read(Filter{MinLevel: Warn, Module: "queue"})
	for _, l := range lines {
		if l.Level < Warn || l.Module != "queue" {
			t.Fatalf("%+v", l)
		}
	}
	if len(lines) != 5 || dropped != 0 || next != 30 {
		t.Fatalf("%d %d %d", len(lines), dropped, next)
	}
	lines, _, _ = r.read(Filter{Since: 25})
	if len(lines) != 5 || lines[0].Seq != 26 {
		t.Fatalf("since: %d", len(lines))
	}
	lines, _, _ = r.read(Filter{Limit: 3, Text: "line 2"})
	if len(lines) != 3 || lines[0].Message != "line 27" || lines[2].Message != "line 29" {
		t.Fatalf("limit: %v", lines)
	}
	if lines, _, next := r.read(Filter{Since: 30}); len(lines) != 0 || next != 30 {
		t.Fatal("nothing after the newest")
	}
}

func TestRingCountsDroppedAfterSince(t *testing.T) {
	r := newRing(1000, RecentBytes)
	fill(r, 1500, func(int) *Line { return &Line{} })
	if _, dropped, _ := r.read(Filter{Since: 100}); dropped != 400 {
		t.Fatalf("dropped %d", dropped)
	}
	if _, dropped, _ := r.read(Filter{Since: 500}); dropped != 0 {
		t.Fatalf("dropped %d", dropped)
	}
	if _, dropped, _ := r.read(Filter{Since: 499}); dropped != 1 {
		t.Fatalf("dropped %d", dropped)
	}
	empty := newRing(1000, RecentBytes)
	if l, d, n := empty.read(Filter{}); l != nil || d != 0 || n != 0 {
		t.Fatal("empty ring")
	}
}
