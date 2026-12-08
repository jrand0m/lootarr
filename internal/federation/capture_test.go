// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/tv"
)

func sameOps(t *testing.T, got []crdt.Delta, want ...string) {
	t.Helper()
	g := opsOf(got)
	slices.Sort(g)
	slices.Sort(want)
	if !slices.Equal(g, want) {
		t.Fatalf("changes\n got  %v\n want %v", g, want)
	}
}

func TestALocalAddBecomesAnAddWithItsFieldsReadLive(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603, ProfileKey: "hd1080p"})
	uhd := "uhd"
	_, _ = n.lib.Movies().Update(bg, m.ID, movies.Patch{ProfileKey: &uhd}) // later than the add event
	n.deliver()
	sameOps(t, n.own(), "add movie:tmdb:603", `set monitored=true`, `set profile="uhd"`, `set minAvailability="released"`)
	if o := observed(t, n, "movie:tmdb:603"); o.LocalID != m.ID || o.LocalKind != "movie" || !strings.Contains(o.Dots, `"origin":"sa~`) {
		t.Fatalf("baseline %+v", o)
	}
	if !n.doc("movie:tmdb:603").Present() {
		t.Fatal("document not present")
	}
}

func TestALocalEditBecomesASetOfTheChangedFieldOnly(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	before := len(n.own())
	off := false
	_, _ = n.lib.Movies().Update(bg, m.ID, movies.Patch{Monitored: &off})
	n.deliver()
	sameOps(t, n.own()[before:], "set monitored=false")
	n.deliver() // nothing new: nothing captured
	if len(n.own()) != before+1 {
		t.Fatalf("captured again: %v", opsOf(n.own()[before:]))
	}
}

func TestFederationAndImportedEventsAreNotCaptured(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.skip()
	ev := domain.Event{Type: domain.EvItemAdded, Kind: domain.KindMovie, Items: []domain.EventItem{m.EventItem()}}
	ev.Data = domain.ItemEventData{Origin: "federation"}
	n.s.OnEvent(bg, ev)
	ev.Data, ev.Imported = domain.ItemEventData{Origin: "user"}, true
	n.s.OnEvent(bg, ev)
	ev.Imported, ev.Type = false, domain.EvGrabSent
	n.s.OnEvent(bg, ev)
	if got := n.own(); len(got) != 0 {
		t.Fatalf("captured %v", opsOf(got))
	}
}

func TestAKindSharedWithNoPeerIsNotCaptured(t *testing.T) {
	n := newNode(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Kinds = []domain.MediaKind{domain.KindMusic}
		c.Peers["ee"] = p
	}).start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("captured %v", opsOf(got))
	}
}

func TestEpisodeAndAlbumEventsMapToTheirSeriesAndArtist(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.KnowSeries(1399, map[int]int{1: 2})
	n.lib.KnowArtist(artist, albumA)
	s, _, _ := n.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	a, _, _ := n.lib.Music().Add(bg, music.AddRequest{MBID: artist})
	n.deliver()
	before := len(n.own())
	eps, _ := n.lib.TV().Episodes(bg, s.ID)
	_, _ = n.lib.TV().SetEpisodesMonitored(bg, []int64{eps[1].ID}, false)
	albums, _ := n.lib.Music().Albums(bg, a.ID)
	_, _ = n.lib.Music().SetAlbumsMonitored(bg, []int64{albums[0].ID}, false)
	n.deliver()
	sameOps(t, n.own()[before:], "set episode.S01E02.monitored=false", "set album."+albumA+".monitored=false")
}

func TestALocalDeleteRemovesOnlyTheObservedAdds(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.lib.Movies().Delete(bg, m.ID)
	n.deliver()
	own := n.own()
	rm := own[len(own)-1]
	var observedDot crdt.Dot
	for d := range own[0].Item.Adds {
		observedDot = d
	}
	if _, ok := rm.Item.Removed[observedDot]; !ok || len(rm.Item.Removed) != 1 {
		t.Fatalf("remove %+v, observed add %v", rm.Item.Removed, observedDot)
	}
	if n.doc("movie:tmdb:603").Present() || observed(t, n, "movie:tmdb:603").LocalID != 0 {
		t.Fatal("removal not recorded")
	}
	if ops := n.lib.Ops(); slices.ContainsFunc(ops, func(op string) bool { return strings.HasPrefix(op, "movies.add") && len(ops) > 2 }) {
		t.Fatalf("re-added: %v", ops)
	}
}

func TestADeleteOfAnUnknownItemIsIgnored(t *testing.T) {
	n := newNode(t, nil).start()
	n.s.OnEvent(bg, domain.Event{Type: domain.EvItemDeleted, Kind: domain.KindMovie,
		Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 42}}}, Data: domain.ItemEventData{Origin: "user"}})
	if len(n.own()) != 0 {
		t.Fatal("captured a deletion nobody saw")
	}
}

func TestReconcileAtStartCapturesTheExistingLibrary(t *testing.T) {
	n := newNode(t, nil)
	n.lib.KnowSeries(1399, map[int]int{1: 1})
	n.lib.KnowArtist(artist)
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	_, _, _ = n.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399, Monitor: "none"})
	_, _, _ = n.lib.Music().Add(bg, music.AddRequest{MBID: artist, Tags: []string{"b", "a"}})
	n.start()
	sameOps(t, n.own(), "add movie:tmdb:603", "set monitored=true", `set profile="hd1080p"`, `set minAvailability="released"`,
		"add tv:tmdb:1399", "set monitored=true", `set profile="hd1080p"`, `set monitorNew="all"`, "set tags=[]",
		"set season.1.monitored=false", "set episode.S01E01.monitored=false",
		"add music:mb:"+artist, "set monitored=true", `set profile="standard"`, `set monitorNew="all"`, `set tags=["a","b"]`)
}

func TestMigrationAndDroppedEventsRunAReconcile(t *testing.T) {
	n := newNode(t, nil).start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.skip() // adopted without events reaching the federation
	n.s.OnEvent(bg, domain.Event{Type: domain.EvMigrationComplete})
	n.s.Settle()
	if got := len(n.own()); got != 4 {
		t.Fatalf("after migration %d changes", got)
	}
	m, _ := n.lib.Movies().ByTMDB(603)
	off := false
	_, _ = n.lib.Movies().Update(bg, m.ID, movies.Patch{Monitored: &off})
	n.skip()
	n.s.OnDropped(bg)
	n.s.Settle()
	sameOps(t, n.own()[4:], "set monitored=false")
}

func TestReconcileNoticesItemsDeletedWhileAway(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.lib.Movies().Delete(bg, m.ID)
	n.skip()
	if err := n.s.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if n.doc("movie:tmdb:603").Present() {
		t.Fatal("deletion while away not captured")
	}
}

// (a) A local delete not yet captured when a remote edit of the item
// arrives: the delete wins here and replicates; the item is not re-added.
func TestALocalDeleteBeatsALaterRemoteEdit(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.lib.Movies().Delete(bg, m.ID) // its event is still on the way
	n.receive(n.set("ee", "movie:tmdb:603", "monitored", "false"))
	if _, ok := n.lib.Movies().ByTMDB(603); ok {
		t.Fatalf("re-added: %v", n.lib.Ops())
	}
	if n.doc("movie:tmdb:603").Present() {
		t.Fatal("the local delete did not replicate")
	}
	n.deliver() // the late event changes nothing
	if _, ok := n.lib.Movies().ByTMDB(603); ok {
		t.Fatal("re-added after the late event")
	}
}

// (c) A metadata refresh creates an album while a peer's value for it waits
// as pending: the peer's value is applied and no newer local value is made.
func TestARefreshedAlbumTakesThePendingRemoteValue(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.KnowArtist(artist) // no albums known here yet
	k := "music:mb:" + artist
	n.receive(n.from("ee").Add(key2(t, k)), n.set("ee", k, "album."+albumA+".monitored", "true"))
	a, ok := n.lib.Music().ByMBID(artist)
	if !ok {
		t.Fatal("artist not added")
	}
	if o := observed(t, n, k); !strings.Contains(o.Pending, albumA) {
		t.Fatalf("pending %q", o.Pending)
	}
	n.deliver()
	before := len(n.own())
	n.lib.KnowArtist(artist, albumA)
	n.lib.Music().Refresh(bg, a.ID) // the album arrives unmonitored
	n.deliver()
	albums, _ := n.lib.Music().Albums(bg, a.ID)
	if len(albums) != 1 || !albums[0].Monitored {
		t.Fatalf("pending value not applied: %+v", albums)
	}
	for _, d := range n.own()[before:] {
		if _, ok := d.Item.Fields["album."+albumA+".monitored"]; ok {
			t.Fatalf("a local value was made: %v", opsOf(n.own()[before:]))
		}
	}
	if o := observed(t, n, k); o.Pending != "{}" {
		t.Fatalf("still pending %q", o.Pending)
	}
}

func TestAUserEditOfAReplicatedItemIsCaptured(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.KnowArtist(artist, albumA)
	k := "music:mb:" + artist
	n.receive(n.from("ee").Add(key2(t, k)), n.set("ee", k, "monitored", "true"))
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("applying a peer's add made local changes: %v", opsOf(got))
	}
	a, _ := n.lib.Music().ByMBID(artist)
	albums, _ := n.lib.Music().Albums(bg, a.ID)
	_, _ = n.lib.Music().SetAlbumsMonitored(bg, []int64{albums[0].ID}, true)
	n.deliver()
	sameOps(t, n.own(), "set album."+albumA+".monitored=true")
}
