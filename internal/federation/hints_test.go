// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

const (
	infoHash  = "AABBCCDDEEFF00112233445566778899AABBCCDD"
	leakyGUID = "https://club.example/details.php?id=42&passkey=0123456789abcdef"
	leakyURL  = "https://club.example/download.php?id=42&passkey=0123456789abcdef"
)

// decidedQuality is a grab's quality as the decider writes it, the rung's
// display name; hints carry the rung's id, bluray-1080p.
const decidedQuality = "Bluray-1080p"

var publicTrackers = []string{"udp://open.example:1337/announce"}

// hintNode is a node whose indexers are a private club and a public
// tracker, with a queue the test fills.
type hintNode struct {
	*node
	q  *fedtest.Queue
	ix *fedtest.Indexers
	// quality is the decision's quality as the decider writes it: the
	// display name of the rung.
	quality string
}

func newHintNode(t *testing.T, tweak func(*config.Federation)) *hintNode {
	t.Helper()
	h := &hintNode{node: newNode(t, tweak), q: fedtest.NewQueue(), quality: decidedQuality, ix: fedtest.NewIndexers(
		federation.IndexerIdentity{Key: "club", Def: "clubdef"},
		federation.IndexerIdentity{Key: "tpb", Def: "thepiratebay", Public: true, Trackers: publicTrackers})}
	h.deps = func(d *federation.Deps) { d.Queue, d.Indexers = h.q, h.ix }
	h.start()
	return h
}

// imported records a download of rel from indexer for items and delivers
// its import.completed.
func (h *hintNode) imported(kind domain.MediaKind, proto domain.Protocol, indexer domain.ObjectKey, items ...domain.ItemRef) {
	h.t.Helper()
	rel := domain.Release{Title: "Some.Release.2021.1080p", Protocol: proto, Size: 4 << 30, InfoHash: infoHash, GUID: leakyGUID,
		DownloadURL: leakyURL}
	if indexer != "" {
		rel.Indexers = []domain.IndexerRef{{Key: indexer}}
	}
	id := h.q.Put(store.StoredDownload{Download: domain.Download{Protocol: proto, Kind: kind}},
		domain.Grab{Kind: kind, ItemRefs: items, Release: rel, Decision: domain.Decision{Quality: h.quality, Accepted: true}})
	h.importEvent(id, items...)
}

func (h *hintNode) importEvent(downloadID int64, items ...domain.ItemRef) {
	out := domain.ImportOutcome{DownloadID: downloadID, Status: domain.ImportImported}
	for _, it := range items {
		out.Items = append(out.Items, domain.ImportItem{Item: it, Outcome: "imported"})
	}
	h.s.OnQueueEvent(bg, domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: out}})
	h.s.Settle()
}

func (h *hintNode) hint(key string, unit string) (crdt.Hint, bool) {
	h.t.Helper()
	r, ok := h.doc(key).Hints[crdt.HintKey{Unit: unit, Quality: "bluray-1080p"}]
	if !ok {
		return crdt.Hint{}, false
	}
	var hint crdt.Hint
	if err := json.Unmarshal(r.Value, &hint); err != nil {
		h.t.Fatal(err)
	}
	return hint, true
}

func (h *hintNode) movie(tmdb int64) domain.Movie {
	h.t.Helper()
	m, _, err := h.lib.Movies().Add(bg, movies.AddRequest{TMDBID: tmdb})
	if err != nil {
		h.t.Fatal(err)
	}
	h.deliver()
	return m
}

func TestImportPublishesAHintWithoutSecrets(t *testing.T) {
	h := newHintNode(t, nil)
	m := h.movie(603)
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", m.Ref())
	got, ok := h.hint("movie:tmdb:603", "")
	want := crdt.Hint{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, Size: 4 << 30, Quality: "bluray-1080p",
		InfoHash: strings.ToLower(infoHash), GUIDHash: crdt.HashGUID(leakyGUID), IndexerDef: "clubdef"}
	if !ok || got != want {
		t.Fatalf("hint %+v %v, want %+v", got, ok, want)
	}
	doc, _ := json.Marshal(h.doc("movie:tmdb:603"))
	if strings.Contains(string(doc), "passkey") || strings.Contains(string(doc), "club.example") {
		t.Fatalf("the document carries the guid or the download link: %s", doc)
	}
	if ds := h.own(); len(ds) == 0 || len(ds[len(ds)-1].Item.Hints) != 1 {
		t.Fatal("the hint is not a change of this node")
	}
}

func TestHintIsKeyedByTheQualityIDOfItsDecision(t *testing.T) {
	h := newHintNode(t, nil)
	m := h.movie(603)
	h.quality = "Remux-2160p"
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", m.Ref())
	r, ok := h.doc("movie:tmdb:603").Hints[crdt.HintKey{Unit: "", Quality: "remux-2160p"}]
	var got crdt.Hint
	if ok {
		_ = json.Unmarshal(r.Value, &got)
	}
	if !ok || got.Quality != "remux-2160p" {
		t.Fatalf("hint under remux-2160p %v, quality %q", ok, got.Quality)
	}
}

func TestNoHintForADecisionOfAnUnknownQuality(t *testing.T) {
	h, logs := loggedHintNode(t, nil)
	m := h.movie(603)
	h.quality = "Not A Rung"
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", m.Ref())
	if n := len(h.doc("movie:tmdb:603").Hints); n != 0 || strings.Contains(logs.String(), "publish hint") {
		t.Fatalf("%d hints for an unknown quality, logs:\n%s", n, logs)
	}
}

func TestPublicTorrentHintCarriesABuiltMagnet(t *testing.T) {
	h := newHintNode(t, nil)
	m := h.movie(603)
	h.imported(domain.KindMovie, domain.ProtoTorrent, "tpb", m.Ref())
	got, _ := h.hint("movie:tmdb:603", "")
	want, _ := crdt.BuildMagnet(infoHash, got.Title, publicTrackers)
	if !got.Public || got.IndexerDef != "thepiratebay" || got.Magnet != want {
		t.Fatalf("public hint %+v, magnet want %s", got, want)
	}
}

func TestPublicUsenetHintHasNoMagnet(t *testing.T) {
	h := newHintNode(t, nil)
	m := h.movie(603)
	h.imported(domain.KindMovie, domain.ProtoUsenet, "tpb", m.Ref())
	if got, ok := h.hint("movie:tmdb:603", ""); !ok || got.Magnet != "" || got.Public {
		t.Fatalf("usenet hint %+v %v", got, ok)
	}
}

func TestNoHintForImportsThatWouldMislead(t *testing.T) {
	h := newHintNode(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Kinds = []domain.MediaKind{domain.KindMovie}
		c.Peers["ee"] = p
	})
	m := h.movie(603)
	h.imported(domain.KindMovie, domain.ProtoPeer, "club", m.Ref())
	h.imported(domain.KindMovie, domain.ProtoSource, "club", m.Ref())
	h.imported(domain.KindMovie, domain.ProtoTorrent, "", m.Ref())          // hand-added payload
	h.imported(domain.KindMovie, domain.ProtoTorrent, "gone", m.Ref())      // indexer no longer running
	h.importEvent(0, m.Ref())                                               // manual import
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", movieRef(99)) // not a replicated item
	h.lib.KnowSeries(1399, map[int]int{1: 2})
	s, _, _ := h.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	eps, _ := h.lib.TV().Episodes(bg, s.ID)
	h.imported(domain.KindTV, domain.ProtoTorrent, "club", eps[0].Ref()) // kind not shared
	failed := domain.ImportOutcome{DownloadID: 1, Status: domain.ImportFailed}
	h.s.OnQueueEvent(bg, domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: failed}})
	h.s.Settle()
	for _, key := range []string{"movie:tmdb:603", "tv:tmdb:1399"} {
		if hints := h.doc(key).Hints; len(hints) != 0 {
			t.Fatalf("%s got hints %v", key, hints)
		}
	}
}

func movieRef(id int64) domain.ItemRef { return domain.ItemRef{Kind: domain.KindMovie, ID: id} }

func TestHintUnitsOfEpisodesSeasonPacksAndAlbums(t *testing.T) {
	h := newHintNode(t, nil)
	h.lib.KnowSeries(1399, map[int]int{1: 2, 2: 1})
	s, _, _ := h.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	h.lib.KnowArtist(artist, albumA)
	ar, _, _ := h.lib.Music().Add(bg, music.AddRequest{MBID: artist})
	h.deliver()
	eps, _ := h.lib.TV().Episodes(bg, s.ID)
	albums, _ := h.lib.Music().Albums(bg, ar.ID)
	h.imported(domain.KindTV, domain.ProtoTorrent, "club", eps[2].Ref())
	h.imported(domain.KindTV, domain.ProtoTorrent, "club", eps[0].Ref(), eps[1].Ref())
	h.imported(domain.KindMusic, domain.ProtoTorrent, "club", albums[0].Ref())
	for _, c := range []struct{ key, unit string }{{"tv:tmdb:1399", "S02E01"}, {"tv:tmdb:1399", "S01"}, {"music:mb:" + artist, albumA}} {
		if _, ok := h.hint(c.key, c.unit); !ok {
			t.Errorf("no hint for %s unit %q: %v", c.key, c.unit, h.doc(c.key).Hints)
		}
	}
}
