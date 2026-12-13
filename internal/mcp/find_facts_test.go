// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/tv"
)

func findOut(t *testing.T, h *harness, args map[string]any) FindOut {
	t.Helper()
	var f FindOut
	if err := decodeInto(h.ok(t, "find_media", args).Data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFindMediaAddsGenresRatingAndPeople(t *testing.T) {
	h := newHarness(t)
	h.mv.recs[0].Rating, h.mv.recs[0].Votes = 7.84, 100
	h.mv.recs[0].Genres, h.mv.recs[0].Directors = []string{"Drama", "War"}, []string{"Ann Lee"}
	h.mv.recs[1].Rating = 9 // nobody voted
	h.tvs.lookup[0].Rating, h.tvs.lookup[0].Votes = 8.06, 5
	h.tvs.summary = tv.LookupItem{SeriesRecord: plugin.SeriesRecord{Genres: []string{"Comedy"}, Creators: []string{"Bo Day", "Cy Fox"}}}
	h.mu.lookup[0].Genres = []string{"rock"}
	f := findOut(t, h, map[string]any{"query": "alpha"})
	m, other, s, a := f.Candidates[0], f.Candidates[1], f.Candidates[2], f.Candidates[3]
	if m.Rating != 7.8 || !slices.Equal(m.Genres, []string{"Drama", "War"}) || !slices.Equal(m.Directors, []string{"Ann Lee"}) {
		t.Errorf("movie %+v", m)
	}
	if other.Rating != 0 || other.Genres != nil || other.Directors != nil {
		t.Errorf("a movie with no votes has no rating, and only its own details count: %+v", other)
	}
	if s.Rating != 8.1 || !slices.Equal(s.Genres, []string{"Comedy"}) || !slices.Equal(s.Creators, []string{"Bo Day", "Cy Fox"}) {
		t.Errorf("series %+v", s)
	}
	if !slices.Equal(a.Genres, []string{"rock"}) || a.Rating != 0 {
		t.Errorf("artist %+v", a)
	}
	if !h.c.has("movies.lookup tmdb:10") || !h.c.has("movies.lookup tmdb:30") || !h.c.has("tv.summary 777") {
		t.Errorf("details asked once per match: %v", h.c.list)
	}
}

func TestFindMediaLeavesFactsOutWhenDetailsFail(t *testing.T) {
	h := newHarness(t)
	h.tvs.summary = tv.LookupItem{SeriesRecord: plugin.SeriesRecord{Genres: []string{"Comedy"}}}
	h.tvs.summaryErr = errBoom
	f := findOut(t, h, map[string]any{"query": "show", "kind": "tv"})
	if len(f.Candidates) != 1 || f.Candidates[0].Genres != nil || len(f.Notes) != 0 {
		t.Fatalf("%+v", f)
	}
}

func TestFindMediaSkipsDetailsWithoutAnID(t *testing.T) {
	h := newHarness(t)
	h.mv.recs = []plugin.MovieRecord{{IDs: map[string]string{}, Title: "Nameless"}}
	findOut(t, h, map[string]any{"query": "x", "kind": "movie"})
	if h.c.has("movies.lookup tmdb:") {
		t.Fatal(h.c.list)
	}
}

func TestFactsWaitNoLongerThanTheBudget(t *testing.T) {
	h := newHarness(t)
	defer func(was time.Duration) { factsBudget = was }(factsBudget)
	factsBudget = 20 * time.Millisecond
	h.mv.block = true
	start := time.Now()
	f := findOut(t, h, map[string]any{"query": "x", "kind": "movie"})
	if time.Since(start) > 2*time.Second || len(f.Candidates) != 2 || f.Candidates[0].Genres != nil {
		t.Fatalf("%v %+v", time.Since(start), f)
	}
}

func TestFactsRunAFewAtATime(t *testing.T) {
	var mu sync.Mutex
	running, most := 0, 0
	(&Service{}).eachFact(context.Background(), make([]Candidate, 9), func(context.Context, *Candidate) {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		running--
		mu.Unlock()
	})
	if most != factsWorkers {
		t.Fatalf("at most %d at once, saw %d", factsWorkers, most)
	}
}

func TestFindMediaRatesOneVoteAndMarksTheFirstLibraryRow(t *testing.T) {
	h := newHarness(t)
	h.tvs.lookup = append(h.tvs.lookup, tv.LookupItem{SeriesRecord: plugin.SeriesRecord{IDs: map[string]string{"tmdb": "78"}, Title: "Other"}})
	h.tvs.lookup[0].Rating, h.tvs.lookup[0].Votes = 6.4, 1
	h.mu.lookup = append(h.mu.lookup, h.mu.lookup[0])
	h.mu.lookup[1].MBID, h.mu.lookup[1].LibraryID = "a0000000-0000-4000-8000-000000000002", 0
	for _, kind := range []string{"tv", "music"} {
		f := findOut(t, h, map[string]any{"query": "alpha", "kind": kind})
		if len(f.Candidates) != 2 {
			t.Fatalf("%s: %+v", kind, f.Candidates)
		}
		in, out := f.Candidates[0], f.Candidates[1]
		if !in.InLibrary || in.LibraryID != 1 || out.InLibrary || out.LibraryID != 0 {
			t.Errorf("%s: library id 1 is in the library, 0 is not: %+v %+v", kind, in, out)
		}
		if kind == "tv" && in.Rating != 6.4 {
			t.Errorf("one vote is enough for a rating: %+v", in)
		}
	}
}

func TestFindMediaNotesOnlyWhatFailed(t *testing.T) {
	h := newHarness(t)
	out, err := h.s.findMedia(t.Context(), findArgs{Query: "alpha", Kind: "movie"})
	if f, ok := out.Data.(FindOut); err != nil || !ok || f.Notes != nil {
		t.Fatalf("nothing failed: %+v %v", out.Data, err)
	}
	h.mv.err = errBoom
	if f := findOut(t, h, map[string]any{"query": "alpha", "kind": "movie"}); len(f.Notes) != 1 || f.Notes[0] != "movie: boom" {
		t.Fatalf("one kind failed: %+v", f)
	}
}

func TestResolveKeepsALibraryID(t *testing.T) {
	h := newHarness(t)
	for _, in := range []target{{Kind: "none", ID: 1}, {Kind: "none", AlbumID: 1}} {
		if got, err := h.s.resolve(t.Context(), in); err != nil || got != in {
			t.Errorf("%+v: %+v %v", in, got, err)
		}
	}
}
