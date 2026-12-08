// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
)

var bg = context.Background()

const (
	artist = "0a1b2c3d-0000-4000-8000-000000000001"
	albumA = "0a1b2c3d-0000-4000-8000-0000000000aa"
	albumB = "0a1b2c3d-0000-4000-8000-0000000000bb"
)

// threeNodes is the owner's layout: a and b share movies and music, c
// shares music only with both.
func threeNodes(t *testing.T) *fedtest.Harness {
	h := fedtest.New(t)
	for _, id := range []string{"a", "b", "c"} {
		h.Node(id).Lib.KnowArtist(artist, albumA, albumB)
	}
	h.Link("a", "b", domain.KindMovie, domain.KindMusic)
	h.Link("a", "c", domain.KindMusic)
	h.Link("b", "c", domain.KindMusic)
	return h
}

func albumMonitoring(t *testing.T, n *fedtest.Node) map[string]bool {
	t.Helper()
	a, ok := n.Lib.Music().ByMBID(artist)
	if !ok {
		return nil
	}
	albums, _ := n.Lib.Music().Albums(bg, a.ID)
	out := map[string]bool{}
	for _, al := range albums {
		out[al.MBID] = al.Monitored
	}
	return out
}

func TestAddReplicatesByKind(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	a := h.N("a")
	ar, _, _ := a.Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	albums, _ := a.Lib.Music().Albums(bg, ar.ID)
	_, _ = a.Lib.Music().SetAlbumsMonitored(bg, []int64{albums[1].ID}, false)
	_, _, _ = a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603, ProfileKey: "uhd"})
	h.Advance(30 * time.Second)
	want := map[string]bool{albumA: true, albumB: false}
	for _, id := range []string{"b", "c"} {
		if got := albumMonitoring(t, h.N(id)); len(got) != 2 || got[albumA] != want[albumA] || got[albumB] != want[albumB] {
			t.Fatalf("%s album monitoring %v", id, got)
		}
	}
	if m, ok := h.N("b").Lib.Movies().ByTMDB(603); !ok || m.ProfileKey != "uhd" {
		t.Fatalf("movie on b: %+v %v", m, ok)
	}
	h.Advance(time.Hour) // anti-entropy rounds too
	if _, ok := h.N("c").Lib.Movies().ByTMDB(603); ok {
		t.Fatal("the movie reached c")
	}
	if kinds := h.N("c").Kinds(); !slices.Equal(kinds, []domain.MediaKind{domain.KindMusic}) {
		t.Fatalf("c holds documents of %v", kinds)
	}
	if dumps := []string{h.N("a").Dump(), h.N("b").Dump()}; dumps[0] != dumps[1] {
		t.Fatalf("a and b differ:\n%s\n%s", dumps[0], dumps[1])
	}
}

func historyOf(n *fedtest.Node, typ domain.EventType) []domain.Event {
	var out []domain.Event
	for _, ev := range n.History() {
		if ev.Type == typ {
			out = append(out, ev)
		}
	}
	return out
}

func TestHistoryNamesOrigin(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	a, b := h.N("a"), h.N("b")
	m, _, _ := a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	h.Advance(5 * time.Second)
	added := historyOf(b, domain.EvItemAdded)
	if len(added) != 1 || added[0].Actor != "federation:A" || added[0].Data.(domain.ItemEventData).Node != "a" {
		t.Fatalf("b's history of the add: %+v", added)
	}
	off := false
	_, _ = a.Lib.Movies().Update(bg, m.ID, movies.Patch{Monitored: &off})
	h.Advance(5 * time.Second)
	a.Lib.Movies().Delete(bg, m.ID)
	h.Advance(5 * time.Second)
	applied := historyOf(b, domain.EvFederationApplied)
	if len(applied) != 2 {
		t.Fatalf("b's applied history %+v", applied)
	}
	for i, op := range []string{"monitored", "remove"} {
		d := applied[i].Data.(domain.FederationAppliedData)
		if applied[i].Actor != "federation:A" || d.OriginNode != "a" || d.OriginName != "A" || !slices.Equal(d.Ops, []string{op}) {
			t.Fatalf("applied %d: %s %+v", i, applied[i].Actor, d)
		}
	}
	if len(historyOf(a, domain.EvFederationApplied)) != 0 {
		t.Fatal("a recorded its own changes as applied from a peer")
	}
	if _, ok := b.Lib.Movies().ByTMDB(603); !ok {
		t.Fatal("a replicated removal deleted the movie on b")
	}
}

func TestProfileFallback(t *testing.T) {
	h := threeNodes(t)
	h.N("b").Lib.SetProfiles(domain.KindMovie, "sd")
	h.Start()
	_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603, ProfileKey: "uhd"})
	h.Advance(5 * time.Second)
	m, ok := h.N("b").Lib.Movies().ByTMDB(603)
	if !ok || m.ProfileKey != "sd" {
		t.Fatalf("b's movie %+v", m)
	}
	applied := historyOf(h.N("b"), domain.EvFederationApplied)
	if len(applied) != 1 || applied[0].Data.(domain.FederationAppliedData).Ops[0] != "profile uhd unknown here; using sd" {
		t.Fatalf("fallback not recorded: %+v", applied)
	}
	h.Advance(time.Hour)
	if v := string(h.N("a").Doc("movie:tmdb:603").Fields["profile"].Value); v != `"uhd"` {
		t.Fatalf("the fallback replicated back to a: %s", v)
	}
}

func TestShadowKindMergesWithoutGrab(t *testing.T) {
	h := threeNodes(t)
	h.N("b").Modes[domain.KindMovie] = domain.ModeShadow
	h.N("c").Modes[domain.KindMusic] = domain.ModeDisabled
	h.Start()
	_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	_, _, _ = h.N("a").Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.Advance(15 * time.Minute)
	b, c := h.N("b"), h.N("c")
	m, ok := b.Lib.Movies().ByTMDB(603)
	if !ok {
		t.Fatal("a shadow kind did not get the library item")
	}
	if got := b.Lib.Searched(); !slices.Contains(got, m.Ref()) {
		t.Fatalf("the shadow kind's own automation was not asked to search: %v", got)
	}
	if _, ok := c.Lib.Music().ByMBID(artist); ok || len(c.Lib.Searched()) != 0 {
		t.Fatal("a disabled kind was applied")
	}
	if !c.Doc("music:mb:" + artist).Present() {
		t.Fatal("a disabled kind was not merged")
	}
}

func TestHistoryNamesTheNodeThatRemoved(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	a, b, c := h.N("a"), h.N("b"), h.N("c")
	_, _, _ = a.Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.Advance(5 * time.Second)
	ar, ok := b.Lib.Music().ByMBID(artist)
	if !ok {
		t.Fatal("b did not receive the artist")
	}
	b.Lib.Music().Delete(bg, ar.ID)
	h.Advance(5 * time.Second)
	applied := historyOf(c, domain.EvFederationApplied)
	if len(applied) != 1 {
		t.Fatalf("c's applied history %+v", applied)
	}
	if d := applied[0].Data.(domain.FederationAppliedData); applied[0].Actor != "federation:B" || d.OriginNode != "b" || d.OriginName != "B" {
		t.Fatalf("c names %s %+v for b's removal", applied[0].Actor, d)
	}
}
