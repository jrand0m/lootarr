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
	for _, other := range []string{"b", "c"} {
		h.Partition("a", other, false)
	}
	h.Advance(2 * 5 * time.Minute)
	sameDumps(t, h, "a", "b", "c")
	field := "album." + albumA + ".monitored"
	fromA, fromC := stampOf(t, h.N("a"), field, "a"), stampOf(t, h.N("c"), field, "c")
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

// stampOf is the stamp of the newest change of field node origin made.
func stampOf(t *testing.T, n *fedtest.Node, field, origin string) crdt.HLC {
	t.Helper()
	var newest crdt.HLC
	for _, d := range n.Log(t) {
		if r, ok := d.Item.Fields[field]; ok && d.Dot.Stream.Origin == origin && r.Stamp.Compare(newest) > 0 {
			newest = r.Stamp
		}
	}
	return newest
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
