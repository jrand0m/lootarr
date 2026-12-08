// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
)

// library has a and b sharing movies, with b joining later; a holds n
// movies before b joins.
func library(t *testing.T, n int, edit func(*config.Federation)) *fedtest.Harness {
	t.Helper()
	h := fedtest.New(t)
	h.Node("a")
	h.Node("b").Configure(edit)
	h.Link("a", "b", domain.KindMovie)
	h.Later("b")
	h.Start()
	for i := range n {
		_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: int64(10_000 + i)})
	}
	h.Advance(time.Minute)
	return h
}

func movieCount(n *fedtest.Node) int {
	c := 0
	_ = n.Lib.Movies().Each(context.Background(), func(domain.Movie) error { c++; return nil })
	return c
}

func TestBootstrapAllIsPaced(t *testing.T) {
	const perHour = 30
	items := 2000
	if raceDetector {
		items = 400 // the pacing is the same; the detector makes every item slow
	}
	h := library(t, items, nil)
	h.Up("b")
	b := h.N("b")
	searched := 0
	for hour := range 3 {
		h.Advance(time.Hour)
		now := len(b.Lib.Searched())
		if now-searched > perHour {
			t.Fatalf("hour %d: %d searches, the pace is %d", hour, now-searched, perHour)
		}
		searched = now
	}
	if got := movieCount(b); got != items {
		t.Fatalf("b holds %d of %d movies", got, items)
	}
	if searched < 2*perHour {
		t.Fatalf("only %d searches in three hours", searched)
	}
}

func TestBootstrapNewSkipsOld(t *testing.T) {
	h := library(t, 5, func(c *config.Federation) { c.Bootstrap = "new" })
	h.Up("b")
	h.Advance(time.Minute)
	b := h.N("b")
	if got := movieCount(b); got != 0 {
		t.Fatalf("b took %d movies older than its join", got)
	}
	if !b.Doc("movie:tmdb:10000").Present() {
		t.Fatal("old items were not merged")
	}
	_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	h.Advance(time.Minute)
	if _, ok := b.Lib.Movies().ByTMDB(603); !ok || movieCount(b) != 1 {
		t.Fatalf("b holds %d movies after a new add", movieCount(b))
	}
}

func TestNewPeerAfterCompactionGetsSnapshot(t *testing.T) {
	h := threeNodes(t)
	h.Later("c")
	h.Start()
	a, b := h.N("a"), h.N("b")
	ar, _, _ := a.Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.Advance(time.Minute)
	a.Lib.Music().Delete(bg, ar.ID)
	h.Advance(time.Minute)
	again, _ := b.Lib.Music().ByMBID(artist)
	on := true
	_, _ = b.Lib.Music().Update(bg, again.ID, music.Patch{Monitored: &on}) // wanted again: a new add
	h.Advance(time.Minute)
	for _, n := range []*fedtest.Node{a, b} {
		if err := n.Service.Forget(bg, "c"); err != nil {
			t.Fatal(err)
		}
	}
	h.Advance(2 * 5 * time.Minute)
	if floor, _ := a.Store.Floor(bg); len(floor) == 0 {
		t.Fatal("nothing was compacted")
	}
	h.Up("c")
	h.Advance(2 * 5 * time.Minute)
	if _, ok := h.N("c").Lib.Music().ByMBID(artist); !ok {
		t.Fatal("the new peer did not get the library")
	}
	if floor, _ := h.N("c").Store.Floor(bg); len(floor) == 0 {
		t.Fatal("c caught up without a snapshot")
	}
	sameDumps(t, h, "a", "b", "c")
}
