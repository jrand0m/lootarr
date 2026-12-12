// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
)

// backfillPair is a and b sharing kinds, each fetching what the other holds.
func backfillPair(t *testing.T, held string, kinds ...domain.MediaKind) *fedtest.Harness {
	h := fedtest.New(t)
	for _, id := range []string{"a", "b"} {
		h.Node(id).Lib.KnowArtist(artist, albumA, albumB)
	}
	h.Link("a", "b", kinds...)
	h.FallBack(config.PeerFallback{Held: held})
	h.Configure(func(c *config.Federation) { c.Transfers.MaxDownloads = 2 })
	h.Start()
	return h
}

// fill runs backfill passes, polls and imports on the nodes for four
// minutes: the peer computes its checksums first, the units follow (well
// before the ten-minute hint wait ends).
func fill(t *testing.T, h *fedtest.Harness, nodes ...*fedtest.Node) {
	t.Helper()
	for range 4 {
		h.Advance(time.Minute)
		for _, n := range nodes {
			if err := n.Service.Backfill(bg); err != nil {
				t.Fatal(err)
			}
			n.Poll()
			n.ImportFinished()
		}
	}
	h.Settle()
}

func experimentOf(t *testing.T, n *fedtest.Node, peer string, kind domain.MediaKind) federation.ExperimentView {
	t.Helper()
	list, err := n.Service.Experiments(bg)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		if e.Peer == peer && e.Kind == kind {
			return e
		}
	}
	t.Fatalf("no %s experiment for %s in %+v", kind, peer, list)
	return federation.ExperimentView{}
}

func TestBackfillFetchesTheMoviesThePeerHoldsWithoutSearching(t *testing.T) {
	h := backfillPair(t, "automatic", domain.KindMovie)
	a, b := h.N("a"), h.N("b")
	var size int64
	for _, id := range []int64{601, 602, 603} {
		m, _, _ := a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: id})
		body := randomBody(1000+int(id), id)
		size += int64(len(body))
		a.Have(m.Ref(), fmt.Sprintf("Movies/M%d/m.mkv", id), body)
	}
	_, _, _ = a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 604}) // a has no file for it
	h.Advance(5 * time.Second)
	fill(t, h, b)
	for _, id := range []int64{601, 602, 603} {
		m, ok := b.Lib.Movies().ByTMDB(id)
		if files, _ := b.Files.FilesOf(bg, m.Ref()); !ok || len(files) != 1 {
			t.Fatalf("movie %d not fetched: %+v", id, files)
		}
	}
	if got := b.Lib.Searched(); len(got) != 0 {
		t.Fatalf("held units must not be searched: %v", got)
	}
	e := experimentOf(t, b, "a", domain.KindMovie)
	if e.ItemsDone != 3 || e.ItemsRemaining != 0 || e.ItemsTotal != 3 || e.ItemsMissing != 1 || e.BytesDone != size ||
		e.BytesTotal != size || e.FinishedAt == nil || e.Estimated {
		t.Fatalf("experiment %+v", e)
	}
}

func TestBackfillOffLeavesWantedUnitsToSearches(t *testing.T) {
	h := backfillPair(t, "off", domain.KindMovie)
	a, b := h.N("a"), h.N("b")
	m, _, _ := a.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: 601})
	a.Have(m.Ref(), "Movies/M/m.mkv", randomBody(100, 1))
	h.Advance(5 * time.Second)
	fill(t, h, b)
	if got := b.PeerDownloads(); len(got) != 0 {
		t.Fatalf("nothing may be fetched: %+v", got)
	}
	if list, _ := b.Service.Experiments(bg); len(list) != 0 {
		t.Fatalf("no experiment without a backfill: %+v", list)
	}
}

func TestBackfillMovesMusicBothWaysAndARestartResetsTheClock(t *testing.T) {
	h := backfillPair(t, "automatic", domain.KindMusic)
	a, b := h.N("a"), h.N("b")
	have := func(n *fedtest.Node, artistID int64, mbid string, seed int64) {
		albums, _ := n.Lib.Music().Albums(bg, artistID)
		for _, al := range albums {
			if al.MBID == mbid {
				n.Have(al.Ref(), "Music/"+mbid+"/01.flac", randomBody(500, seed))
			}
		}
	}
	ar, _, _ := a.Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	have(a, ar.ID, albumA, 1)
	h.Advance(5 * time.Second) // b gets the artist and asks a for album A
	br, _ := b.Lib.Music().ByMBID(artist)
	have(b, br.ID, albumB, 2)
	h.Advance(6 * time.Hour) // a asked b for album B before b had it: it asks again
	fill(t, h, a, b)
	for _, n := range []*fedtest.Node{a, b} {
		id := ar.ID
		if n == b {
			id = br.ID
		}
		albums, _ := n.Lib.Music().Albums(bg, id)
		for _, al := range albums {
			if files, _ := n.Files.FilesOf(bg, al.Ref()); len(files) != 1 {
				t.Fatalf("%s lacks %s: %+v", n.ID, al.MBID, files)
			}
		}
	}
	if e := experimentOf(t, a, "b", domain.KindMusic); e.ItemsDone != 1 || e.BytesDone != 500 {
		t.Fatalf("a from b: %+v", e)
	}
	before := experimentOf(t, b, "a", domain.KindMusic)
	h.Advance(time.Minute)
	if err := b.Service.StartExperiment(bg, "a", domain.KindMusic); err != nil {
		t.Fatal(err)
	}
	h.Settle()
	after := experimentOf(t, b, "a", domain.KindMusic)
	if !after.StartedAt.After(before.StartedAt) || after.ItemsDone != 0 || after.ItemsTotal != 0 {
		t.Fatalf("restart: before %+v after %+v", before, after)
	}
	if err := b.Service.StartExperiment(bg, "a", domain.KindMovie); err == nil {
		t.Fatal("a kind not shared cannot start")
	}
}
