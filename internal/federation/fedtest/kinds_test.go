// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/tv"
)

const show = 1399

// episodes is a node's episode monitoring of the show by code.
func episodes(t *testing.T, n *fedtest.Node) map[string]bool {
	t.Helper()
	s, ok := n.Lib.TV().ByTMDB(show)
	if !ok {
		return nil
	}
	eps, _ := n.Lib.TV().Episodes(bg, s.ID)
	out := map[string]bool{}
	for _, e := range eps {
		out[e.Code()] = e.Monitored
	}
	return out
}

func TestSeriesSeasonsAndEpisodesReplicate(t *testing.T) {
	h := fedtest.New(t)
	for _, id := range []string{"a", "b"} {
		h.Node(id).Lib.KnowSeries(show, map[int]int{1: 2, 2: 1})
	}
	h.Link("a", "b", domain.KindTV)
	h.Start()
	a := h.N("a")
	s, _, _ := a.Lib.TV().Add(bg, tv.AddRequest{TMDBID: show, Monitor: "none"})
	h.Advance(30 * time.Second)
	if err := a.Lib.TV().SetSeasonMonitored(bg, s.ID, 1, true); err != nil {
		t.Fatal(err)
	}
	eps, _ := a.Lib.TV().Episodes(bg, s.ID)
	first, _ := a.Lib.TV().Episode(bg, eps[0].ID)
	_, _ = a.Lib.TV().SetEpisodesMonitored(bg, []int64{first.ID}, false)
	uhd := "uhd"
	_, _ = a.Lib.TV().Update(bg, s.ID, tv.Patch{ProfileKey: &uhd})
	h.Advance(30 * time.Second)
	b := h.N("b")
	if got, want := episodes(t, b), episodes(t, a); len(got) != 3 || !sameFlags(got, want) {
		t.Fatalf("b episodes %v, a %v", got, want)
	}
	if bs, _ := b.Lib.TV().ByTMDB(show); bs.ProfileKey != "uhd" {
		t.Fatalf("b series %+v", bs)
	}
	sameDumps(t, h, "a", "b")
}

func sameFlags(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestEditionLocksAndRefreshedAlbumsReplicate(t *testing.T) {
	h := threeNodes(t)
	h.Start()
	a := h.N("a")
	ar, _, _ := a.Lib.Music().Add(bg, musicAdd())
	h.Advance(30 * time.Second)
	albums, _ := a.Lib.Music().Albums(bg, ar.ID)
	if err := a.Lib.Music().SetEditionLock(bg, albums[0].ID, edition); err != nil {
		t.Fatal(err)
	}
	a.Lib.Music().Refresh(bg, ar.ID)
	h.Advance(30 * time.Second)
	bArtist, _ := h.N("b").Lib.Music().ByMBID(artist)
	bAlbums, _ := h.N("b").Lib.Music().Albums(bg, bArtist.ID)
	if !bAlbums[0].EditionLocked || bAlbums[0].EditionMBID != edition {
		t.Fatalf("b album %+v", bAlbums[0])
	}
	sameDumps(t, h, "a", "b", "c")
}

const edition = "0a1b2c3d-0000-4000-8000-0000000000e1"

func musicAdd() music.AddRequest { return music.AddRequest{MBID: artist} }
