// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
)

const artistKey = "music:mb:" + artist

// sameDumps fails unless every node holds the same replicated state.
func sameDumps(t *testing.T, h *fedtest.Harness, ids ...string) {
	t.Helper()
	first := h.N(ids[0]).Dump()
	for _, id := range ids[1:] {
		if got := h.N(id).Dump(); got != first {
			t.Fatalf("%s and %s differ:\n%s\n%s", ids[0], id, first, got)
		}
	}
}

func TestSurvivorKeepsFederationGoing(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	h.Down("a")
	_, _, _ = h.N("c").Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.Advance(30 * time.Second)
	if _, ok := h.N("b").Lib.Music().ByMBID(artist); !ok {
		t.Fatal("b did not get c's artist while a was down")
	}
	h.Up("a")
	h.Advance(2 * 5 * time.Minute)
	if _, ok := h.N("a").Lib.Music().ByMBID(artist); !ok {
		t.Fatal("a did not catch up after it came back")
	}
	sameDumps(t, h, "a", "b", "c")
}

func TestARelayCarriesChangesAcrossACutLink(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	h.Partition("a", "c", true)
	_, _, _ = h.N("c").Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.Advance(30 * time.Second)
	if _, ok := h.N("a").Lib.Music().ByMBID(artist); !ok {
		t.Fatal("c's artist did not reach a through b within the push delays")
	}
}

// albumOn sets album's monitoring on node id.
func albumOn(t *testing.T, n *fedtest.Node, album string, on bool) {
	t.Helper()
	a, _ := n.Lib.Music().ByMBID(artist)
	albums, _ := n.Lib.Music().Albums(bg, a.ID)
	for _, al := range albums {
		if al.MBID == album {
			_, _ = n.Lib.Music().SetAlbumsMonitored(bg, []int64{al.ID}, on)
		}
	}
}

func TestPartitionConverges(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	_, _, _ = h.N("a").Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.Advance(30 * time.Second)
	for _, other := range []string{"b", "c"} {
		h.Partition("a", other, true)
	}
	albumOn(t, h.N("a"), albumA, false)
	albumOn(t, h.N("c"), albumA, false)
	h.Settle()
	albumOn(t, h.N("c"), albumA, true) // c's last word differs from a's
	albumOn(t, h.N("a"), albumB, false)
	h.Advance(time.Minute)
	field := "album." + albumA + ".monitored"
	fromA, fromC := h.N("a").Doc(artistKey).Fields[field].Stamp, h.N("c").Doc(artistKey).Fields[field].Stamp
	for _, other := range []string{"b", "c"} {
		h.Partition("a", other, false)
	}
	h.Advance(2 * 5 * time.Minute)
	sameDumps(t, h, "a", "b", "c")
	if fromA.Wall != fromC.Wall {
		t.Fatalf("the edits were not concurrent: %v %v", fromA, fromC)
	}
	want := fromC.Compare(fromA) > 0
	for _, id := range []string{"a", "b", "c"} {
		got := albumMonitoring(t, h.N(id))
		if got[albumA] != want || got[albumB] {
			t.Fatalf("%s ends with %v, want %s=%v", id, got, albumA, want)
		}
	}
}

func TestDuplicateAndReorderedDelivery(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	for _, other := range []string{"b", "c"} {
		h.Partition("a", other, true)
	}
	a := h.N("a")
	ar, _, _ := a.Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	albumOn(t, a, albumB, false)
	off := false
	_, _ = a.Lib.Music().Update(bg, ar.ID, music.Patch{Monitored: &off})
	h.Settle()
	ds := a.Log(t)
	inOrder := slices.Clone(ds)
	shuffled := slices.Clone(ds)
	slices.Reverse(shuffled)
	shuffled = append(shuffled, ds...)
	for _, d := range []struct {
		id string
		ds []crdt.Delta
	}{{"b", inOrder}, {"c", shuffled[:len(ds)]}, {"c", shuffled[len(ds):]}} {
		if _, err := h.N(d.id).Service.Merge(bg, "a", d.ds); err != nil {
			t.Fatal(err)
		}
	}
	h.Settle()
	sameDumps(t, h, "a", "b", "c")
	for _, id := range []string{"b", "c"} {
		got, _ := h.N(id).Lib.Music().ByMBID(artist)
		if got.Monitored || albumMonitoring(t, h.N(id))[albumB] {
			t.Fatalf("%s: %+v %v", id, got, albumMonitoring(t, h.N(id)))
		}
	}
	if b, c := h.N("b").Lib.Ops(), h.N("c").Lib.Ops(); len(b) == 0 || len(c) != len(b) {
		t.Fatalf("library writes differ: b %q, c %q", b, c)
	}
}

func TestRestartMidSyncConverges(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	h.Partition("a", "b", true)
	for id := range int64(150) {
		_, _, _ = h.N("b").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 1000 + id})
	}
	h.Settle()
	pages := 0
	h.OnRequest(func(from, to, path string) {
		if from == "a" && to == "b" && path == "/federation/v1/sync" {
			if pages++; pages == 2 {
				h.Partition("a", "b", true) // the exchange breaks after one page
			}
		}
	})
	h.Partition("a", "b", false)
	_ = h.N("a").Service.SyncAll(bg)
	h.OnRequest(nil)
	if pages != 2 {
		t.Fatalf("the exchange did not break mid-way: %d pages", pages)
	}
	h.Restart("a")
	h.Partition("a", "b", false)
	h.Advance(2 * 5 * time.Minute)
	sameDumps(t, h, "a", "b")
	n := 0
	_ = h.N("a").Lib.Movies().Each(bg, func(domain.Movie) error { n++; return nil })
	if n != 150 {
		t.Fatalf("a holds %d movies", n)
	}
}

// moviesOf lists the TMDB ids of the node's movies.
func moviesOf(n *fedtest.Node) []int64 {
	var ids []int64
	_ = n.Lib.Movies().Each(bg, func(m domain.Movie) error { ids = append(ids, m.TMDBID); return nil })
	slices.Sort(ids)
	return ids
}

func TestANodeThatLostItsDatabaseRejoinsAndItsNewAddsReachEveryPeer(t *testing.T) {
	h := fedtest.New(t)
	for _, id := range []string{"a", "b", "c"} {
		h.Node(id)
	}
	h.Link("a", "b", domain.KindMovie)
	h.Link("a", "c", domain.KindMovie)
	h.Link("b", "c", domain.KindMovie)
	h.Start()
	for _, id := range []int64{1, 2, 3} {
		_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: id})
	}
	h.Advance(30 * time.Second)
	h.Lose("a")
	for _, other := range []string{"b", "c"} {
		h.Partition("a", other, true)
	}
	h.Up("a")
	for _, id := range []int64{4, 5} { // before a has synced with anyone
		_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: id})
	}
	h.Settle()
	for _, other := range []string{"b", "c"} {
		h.Partition("a", other, false)
	}
	h.Advance(2 * 5 * time.Minute)
	for _, id := range []string{"a", "b", "c"} {
		if got := moviesOf(h.N(id)); !slices.Equal(got, []int64{1, 2, 3, 4, 5}) {
			t.Fatalf("%s holds movies %v, want 1 to 5", id, got)
		}
	}
	sameDumps(t, h, "a", "b", "c")
}
