// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

// heldPeer answers every manifest with one file, except for the items
// it lacks or is too busy to answer, and counts the questions.
type heldPeer struct {
	mu    sync.Mutex
	lacks []string
	busy  []string
	asked []string
}

func (p *heldPeer) Do(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := r.PathValue("key")
	if key == "" {
		parts := strings.Split(r.URL.Path, "/")
		key = parts[len(parts)-2]
	}
	p.asked = append(p.asked, key+"|"+r.URL.Query().Get("unit"))
	body, status := `{"item":"x","release":"Release","etag":"e","files":[{"index":0,"name":"a.mkv","size":700,"sha256":"`+strings.Repeat("a", 64)+`"}]}`, http.StatusOK
	if slices.Contains(p.lacks, key) {
		body, status = `{"code":"not_found","message":"no"}`, http.StatusNotFound
	}
	if slices.Contains(p.busy, key) {
		body, status = `{"code":"busy","message":"later"}`, http.StatusInternalServerError
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// grabber accepts every peer release, records the grabs and stores the
// transfer the peer client would start.
type grabber struct {
	federation.Searcher
	st      store.Federation
	mu      sync.Mutex
	grabbed []string
	jobs    []string
}

func (g *grabber) DecideHinted(context.Context, federation.Target, federation.HintedRelease) (federation.Decision, error) {
	return federation.Decision{Accepted: true}, nil
}

func (g *grabber) GrabHinted(_ context.Context, t federation.Target, h federation.HintedRelease) (federation.Decision, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.grabbed = append(g.grabbed, t.Item.String())
	parts := strings.SplitN(strings.TrimPrefix(h.Payload.URL, "peer:"), "/", 3)
	id := peerdl.JobID(parts[0], parts[1], parts[2])
	g.jobs = append(g.jobs, id)
	return federation.Decision{Accepted: true}, g.st.PutTransfer(context.Background(), store.FedTransfer{ClientID: id, ItemKey: parts[1], Unit: parts[2],
		Peer: parts[0], Category: "c", Folder: "/f", State: "queued", Size: h.Release.Size})
}

func heldNode(t *testing.T, peer *heldPeer, g *grabber, files *fedtest.Files) *node {
	n := newNode(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Fallback.Held = "automatic"
		c.Peers["ee"] = p
		c.Transfers.MaxDownloads = 10
	})
	n.deps = func(d *federation.Deps) {
		g.Searcher, g.st = d.Search, d.Store
		d.Search, d.Library, d.HTTP = g, files, func(string) federation.Doer { return peer }
	}
	return n
}

func TestABackfillPassAsksThePeerForEveryWantedUnitOfEachKind(t *testing.T) {
	peer, g, files := &heldPeer{}, &grabber{}, fedtest.NewFiles()
	n := heldNode(t, peer, g, files)
	n.lib.KnowSeries(1399, map[int]int{1: 2})
	n.lib.KnowArtist(artist, albumA, albumB)
	n.start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 604})
	off := false
	unmonitored, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 605})
	_, _ = n.lib.Movies().Update(bg, unmonitored.ID, movies.Patch{Monitored: &off})
	sr, _, _ := n.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	ar, _, _ := n.lib.Music().Add(bg, music.AddRequest{MBID: artist})
	albums, _ := n.lib.Music().Albums(bg, ar.ID)
	eps, _ := n.lib.TV().Episodes(bg, sr.ID)
	files.Add(albums[1].Ref(), "/m/b.flac", "flac") // album B is here already
	files.Add(eps[1].Ref(), "/t/e2.mkv", "hd")      // so is S01E02
	peer.lacks = []string{"movie:tmdb:604"}
	n.deliver() // the new items start a pass
	n.s.Settle()
	slices.Sort(peer.asked)
	want := []string{"movie:tmdb:603|", "movie:tmdb:604|", "music:mb:" + artist + "|" + albumA, "tv:tmdb:1399|S01E01"}
	if !slices.Equal(peer.asked, want) {
		t.Fatalf("asked %v\nwant  %v", peer.asked, want)
	}
	if len(g.grabbed) != 3 || !slices.Contains(g.grabbed, m.Ref().String()) {
		t.Fatalf("grabbed %v", g.grabbed)
	}
	list, err := n.s.Experiments(bg)
	if err != nil {
		t.Fatal(err)
	}
	byKind := map[domain.MediaKind]federation.ExperimentView{}
	for _, e := range list {
		byKind[e.Kind] = e
	}
	if e := byKind[domain.KindMovie]; e.ItemsRemaining != 1 || e.ItemsMissing != 1 || e.BytesTotal != 700 || len(list) != 3 {
		t.Fatalf("experiments %+v", list)
	}
	// the transfers vanish without an import: the units wait an hour, then are asked again
	for _, id := range g.jobs {
		_ = n.st.DeleteTransfer(bg, id)
	}
	if err := n.s.Backfill(bg); err != nil {
		t.Fatal(err)
	}
	pending, _ := n.st.BackfillIn(bg, store.BackfillPending)
	if len(pending) != 3 || slices.ContainsFunc(pending, func(b store.FedBackfill) bool { return !b.RetryAt.Equal(n.clock.Now().Add(time.Hour)) }) {
		t.Fatalf("lost fetches wait an hour: %+v", pending)
	}
	files.Add(m.Ref(), "/m/603.mkv", "hd") // imported another way
	n.clock.Advance(time.Hour)
	before := len(peer.asked)
	if err := n.s.Backfill(bg); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(peer.asked[before:], "movie:tmdb:603|") {
		t.Fatal("a unit that has its file is not asked for again")
	}
	if rows, _ := n.st.BackfillIn(bg, store.BackfillPending); slices.ContainsFunc(rows, func(b store.FedBackfill) bool { return b.ItemKey == "movie:tmdb:603" }) {
		t.Fatal("it leaves the list")
	}
}

func TestABackfillPassFillsOnlyTheFreeSlots(t *testing.T) {
	peer, g, files := &heldPeer{}, &grabber{}, fedtest.NewFiles()
	n := heldNode(t, peer, g, files)
	n.start()
	n.cfg.Transfers.MaxDownloads = 1
	if err := n.st.PutTransfer(bg, store.FedTransfer{ClientID: "peer-x", ItemKey: "movie:tmdb:9", Peer: "ee", Category: "c", Folder: "/f",
		State: "downloading", CreatedAt: n.clock.Now(), UpdatedAt: n.clock.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{601, 602, 603} {
		_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: id})
	}
	n.deliver()
	n.s.Settle()
	if len(peer.asked) != 0 {
		t.Fatalf("no slot is free: %v", peer.asked)
	}
	n.cfg.Transfers.MaxDownloads = 3
	if err := n.s.Backfill(bg); err != nil {
		t.Fatal(err)
	}
	if len(g.grabbed) != 2 {
		t.Fatalf("two slots: %v", g.grabbed)
	}
}
