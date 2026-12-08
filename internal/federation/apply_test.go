// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
)

const movie = "movie:tmdb:603"

// remoteMovie receives a movie added on ee with the given fields.
func remoteMovie(n *node, fields map[string]string) {
	n.t.Helper()
	ds := []crdt.Delta{n.from("ee").Add(key2(n.t, movie))}
	for _, f := range slices.Sorted(mapsKeys(fields)) {
		ds = append(ds, n.set("ee", movie, f, fields[f]))
	}
	n.receive(ds...)
}

func mapsKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func onlyCalls(t *testing.T, lib *fedtest.Library, want ...string) {
	t.Helper()
	if got := lib.Ops(); !slices.Equal(got, want) {
		t.Fatalf("service calls\n got  %q\n want %q", got, want)
	}
	for _, c := range lib.Calls() {
		if c.Origin != "federation" || c.Actor != "federation:EE" {
			t.Fatalf("call %q made as %s/%s", c.Op, c.Actor, c.Origin)
		}
	}
}

func appliedOps(n *node) [][]string {
	var out [][]string
	for _, ev := range n.events.Of(domain.EvFederationApplied) {
		d := ev.Data.(domain.FederationAppliedData)
		if ev.Actor != "federation:EE" || d.OriginNode != "ee" || d.OriginName != "EE" || d.ItemKey == "" {
			n.t.Fatalf("applied event %+v %+v", ev, d)
		}
		out = append(out, d.Ops)
	}
	return out
}

func TestARemoteAddIsAddedWithItsSettingsAndQueuedForSearch(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true", "profile": `"uhd"`, "minAvailability": `"announced"`})
	onlyCalls(t, n.lib, "movies.add 603 profile=uhd monitored=true minAvailability=announced search=false")
	if len(appliedOps(n)) != 0 {
		t.Fatal("an add is in History through item.added, not federation.applied")
	}
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("the applied add came back as a local change: %v", opsOf(got))
	}
	n.clock.Advance(10 * time.Minute)
	n.s.Settle()
	m, _ := n.lib.Movies().ByTMDB(603)
	if got := n.lib.Searched(); len(got) != 1 || got[0] != m.Ref() {
		t.Fatalf("searched %v", got)
	}
}

func TestARemoteEditWritesOnlyTheChangedFieldAndIsRecorded(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.lib.ResetCalls()
	n.receive(n.set("ee", movie, "monitored", "false"), n.set("ee", movie, "profile", `"hd1080p"`))
	m, _ := n.lib.Movies().ByTMDB(603)
	onlyCalls(t, n.lib, "movies.update 1 monitored=false")
	if got := appliedOps(n); len(got) != 1 || !slices.Equal(got[0], []string{"monitored"}) || m.Monitored {
		t.Fatalf("history %v", got)
	}
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("echo: %v", opsOf(got))
	}
}

func TestARemoteRemovalUnmonitorsAndNeverDeletes(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.lib.ResetCalls()
	it := n.doc(movie)
	var dots []crdt.Dot
	for d := range it.Adds {
		dots = append(dots, d)
	}
	rm, _ := n.from("ee").Remove(key2(t, movie), dots)
	n.receive(rm)
	onlyCalls(t, n.lib, "movies.update 1 monitored=false")
	if got := appliedOps(n); len(got) != 1 || got[0][0] != "remove" {
		t.Fatalf("history %v", got)
	}
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatal("the movie left the library")
	}
	n.clock.Advance(time.Hour)
	n.s.Settle()
	if len(n.lib.Searched()) != 0 {
		t.Fatal("a removed item was still searched")
	}
	n.deliver()
	n.receive(n.set("ee", movie, "profile", `"uhd"`))
	if got := n.lib.Ops(); len(got) != 1 {
		t.Fatalf("an absent item was edited again: %v", got)
	}
}

func TestUserMonitoringARemovedItemAgainWantsItEverywhere(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	it := n.doc(movie)
	var dots []crdt.Dot
	for d := range it.Adds {
		dots = append(dots, d)
	}
	rm, _ := n.from("ee").Remove(key2(t, movie), dots)
	n.receive(rm)
	n.deliver()
	m, _ := n.lib.Movies().ByTMDB(603)
	on := true
	_, _ = n.lib.Movies().Update(bg, m.ID, movies.Patch{Monitored: &on})
	n.deliver()
	if !n.doc(movie).Present() {
		t.Fatalf("re-monitoring did not re-add: %v", opsOf(n.own()))
	}
}

func TestSeriesSeasonsAndEpisodesAreAppliedWithoutEcho(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.KnowSeries(1399, map[int]int{1: 2, 2: 1})
	k := "tv:tmdb:1399"
	n.receive(n.from("ee").Add(key2(t, k)), n.set("ee", k, "monitored", "true"), n.set("ee", k, "season.1.monitored", "true"),
		n.set("ee", k, "episode.S01E02.monitored", "false"), n.set("ee", k, "episode.S03E01.monitored", "true"))
	onlyCalls(t, n.lib, "tv.add 1399 profile=hd1080p monitor=none monitorNew=all search=false",
		"tv.season 1 S01 monitored=true", "tv.episodes [3] monitored=false")
	if o := observed(t, n, k); !strings.Contains(o.Pending, "S03E01") {
		t.Fatalf("pending %s", o.Pending)
	}
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("echo: %v", opsOf(got))
	}
}

func TestAlbumsAndEditionLocksAreApplied(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.KnowArtist(artist, albumA, albumB)
	k := "music:mb:" + artist
	n.receive(n.from("ee").Add(key2(t, k)), n.set("ee", k, "profile", `"lossless"`), n.set("ee", k, "album."+albumA+".monitored", "true"),
		n.set("ee", k, "album."+albumA+".edition", `"`+ed1+`"`))
	onlyCalls(t, n.lib, "music.add "+artist+" profile=lossless monitor=none monitorNew=all search=false",
		"music.albums [2] monitored=true", `music.edition 2 "`+ed1+`"`)
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("echo: %v", opsOf(got))
	}
	n.lib.ResetCalls()
	n.receive(n.set("ee", k, "album."+albumA+".edition", `""`))
	onlyCalls(t, n.lib, `music.edition 2 ""`)
}

func TestAnUnknownProfileFallsBackToTheDefaultAndSaysSo(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"profile": `"remux-2160p"`})
	onlyCalls(t, n.lib, "movies.add 603 profile=hd1080p monitored=true minAvailability=released search=false")
	if got := appliedOps(n); len(got) != 1 || got[0][0] != "profile remux-2160p unknown here; using hd1080p" {
		t.Fatalf("history %v", got)
	}
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("the fallback replicated back: %v", opsOf(got))
	}
}

func TestAMetadataFailureIsRetriedLater(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.MetadataDown(true)
	remoteMovie(n, map[string]string{"monitored": "true"})
	if o := observed(t, n, movie); o.ApplyError == "" || o.LocalID != 0 {
		t.Fatalf("failure not recorded: %+v", o)
	}
	n.lib.MetadataDown(false)
	if err := n.s.ApplyPending(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatal("not added on retry")
	}
	if o := observed(t, n, movie); o.ApplyError != "" || o.LocalID == 0 {
		t.Fatalf("after retry %+v", o)
	}
}

func TestADisabledKindIsMergedButNotApplied(t *testing.T) {
	n := newNode(t, nil)
	n.modes = func(k domain.MediaKind) domain.KindMode { return domain.ModeDisabled }
	n.start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	if len(n.lib.Ops()) != 0 || !n.doc(movie).Present() {
		t.Fatalf("calls %v", n.lib.Ops())
	}
}

func TestTheApplyTagFilterNarrowsWhatIsAdded(t *testing.T) {
	n := newNode(t, func(c *config.Federation) { c.Apply = map[domain.MediaKind][]string{domain.KindMusic: {"shared"}} }).start()
	n.lib.KnowArtist(artist)
	k := "music:mb:" + artist
	n.receive(n.from("ee").Add(key2(t, k)), n.set("ee", k, "tags", `["mine"]`))
	if len(n.lib.Ops()) != 0 {
		t.Fatalf("untagged item applied: %v", n.lib.Ops())
	}
	n.receive(n.set("ee", k, "tags", `["shared"]`))
	if _, ok := n.lib.Music().ByMBID(artist); !ok {
		t.Fatal("tagged item not applied")
	}
}

// (b) A user's edit that lands between the federation's write and its
// baseline update is replicated on the next pass.
func TestAnEditDuringAnApplyIsStillReplicated(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.deliver()
	once := true
	n.lib.AfterFederationWrite(func() {
		if once {
			once = false
			m, _ := n.lib.Movies().ByTMDB(603)
			uhd := "uhd"
			_, _ = n.lib.Movies().Update(bg, m.ID, movies.Patch{ProfileKey: &uhd})
		}
	})
	n.receive(n.set("ee", movie, "monitored", "false"))
	n.deliver()
	if got := opsOf(n.own()); !slices.Equal(got, []string{`set profile="uhd"`}) {
		t.Fatalf("captured %v", got)
	}
	if v := n.doc(movie).Fields["profile"].Value; string(v) != `"uhd"` {
		t.Fatalf("replicated profile %s", v)
	}
}

// (d) A local delete made before a peer's concurrent add arrived removes
// only what this node had; the peer's add keeps the item wanted.
func TestALocalDeleteLeavesAConcurrentRemoteAddAlive(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.lib.Movies().Delete(bg, m.ID) // not delivered yet
	n.receive(n.from("ee").Add(key2(t, movie)))
	if !n.doc(movie).Present() {
		t.Fatal("the concurrent add was removed")
	}
	own := n.own()
	if rm := own[len(own)-1]; len(rm.Item.Removed) != 1 {
		t.Fatalf("removed %v", rm.Item.Removed)
	}
	if _, ok := n.lib.Movies().ByTMDB(603); !ok {
		t.Fatal("the still-wanted item is not in the library")
	}
}

func TestGrowOnlyKeepsALocalDeleteLocal(t *testing.T) {
	n := newNode(t, func(c *config.Federation) { c.Mode = "grow-only" }).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	before := len(n.own())
	n.lib.Movies().Delete(bg, m.ID)
	n.deliver()
	if len(n.own()) != before || !n.doc(movie).Present() {
		t.Fatalf("grow-only replicated a removal: %v", opsOf(n.own()[before:]))
	}
	n.receive(n.set("ee", movie, "monitored", "false"))
	if _, ok := n.lib.Movies().ByTMDB(603); ok {
		t.Fatal("re-added here after a local delete")
	}
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	if observed(t, n, movie).Suppressed {
		t.Fatal("a local re-add did not clear the suppression")
	}
}

func TestNothingIsEverDeletedOrMoved(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.KnowArtist(artist, albumA)
	remoteMovie(n, map[string]string{"monitored": "true", "profile": `"uhd"`})
	k := "music:mb:" + artist
	n.receive(n.from("ee").Add(key2(t, k)))
	for _, op := range n.lib.Ops() {
		if strings.Contains(op, "delete") || strings.Contains(op, "rootFolder") {
			t.Fatalf("forbidden call %q", op)
		}
	}
}
