// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

// loggedHintNode is a hint node whose log the test reads; drop removes
// ports before it starts.
func loggedHintNode(t *testing.T, drop func(d *federation.Deps)) (*hintNode, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	h := &hintNode{node: newNode(t, nil), q: fedtest.NewQueue(), quality: decidedQuality, ix: fedtest.NewIndexers(
		federation.IndexerIdentity{Key: "club", Def: "clubdef"})}
	h.deps = func(d *federation.Deps) {
		d.Queue, d.Indexers = h.q, h.ix
		d.Log = slog.New(slog.NewTextHandler(logs, nil))
		if drop != nil {
			drop(d)
		}
	}
	h.start()
	return h, logs
}

// importWith delivers an import of downloadID with status and the items'
// outcomes.
func (h *hintNode) importWith(downloadID int64, status domain.ImportStatus, outcomes map[domain.ItemRef]string) {
	out := domain.ImportOutcome{DownloadID: downloadID, Status: status}
	for it, o := range outcomes {
		out.Items = append(out.Items, domain.ImportItem{Item: it, Outcome: o})
	}
	h.s.OnQueueEvent(bg, domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: out}})
	h.s.Settle()
}

// clubDownload queues a club torrent download for items and returns its id.
func (h *hintNode) clubDownload(items ...domain.ItemRef) int64 {
	rel := domain.Release{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, Size: 4 << 30, InfoHash: infoHash,
		Indexers: []domain.IndexerRef{{Key: "club"}}}
	return h.q.Put(store.StoredDownload{Download: domain.Download{Protocol: domain.ProtoTorrent, Kind: domain.KindMovie}},
		domain.Grab{Kind: domain.KindMovie, ItemRefs: items, Release: rel, Decision: domain.Decision{Quality: "Bluray-1080p", Accepted: true}})
}

func (h *hintNode) hinted(key string) bool { _, ok := h.hint(key, ""); return ok }

func TestAFailedImportPublishesNoHint(t *testing.T) {
	h, _ := loggedHintNode(t, nil)
	m := h.movie(603)
	h.importWith(h.clubDownload(m.Ref()), domain.ImportFailed, map[domain.ItemRef]string{m.Ref(): "imported"})
	if h.hinted("movie:tmdb:603") {
		t.Fatal("a failed import published a hint")
	}
}

func TestANodeWithoutQueueOrIndexersPublishesNoHint(t *testing.T) {
	for name, drop := range map[string]func(d *federation.Deps){
		"no queue":    func(d *federation.Deps) { d.Queue = nil },
		"no indexers": func(d *federation.Deps) { d.Indexers = nil },
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := loggedHintNode(t, drop)
			m := h.movie(603)
			h.importWith(h.clubDownload(m.Ref()), domain.ImportImported, map[domain.ItemRef]string{m.Ref(): "imported"})
			if h.hinted("movie:tmdb:603") {
				t.Fatal("published a hint it cannot trace")
			}
		})
	}
}

func TestAnImportOfAnUnknownDownloadIsLogged(t *testing.T) {
	h, logs := loggedHintNode(t, nil)
	m := h.movie(603)
	h.importWith(999, domain.ImportImported, map[domain.ItemRef]string{m.Ref(): "imported"})
	if !strings.Contains(logs.String(), "publish hint") {
		t.Fatalf("logs %q", logs.String())
	}
}

func TestImportsGivingNoHintLogNothing(t *testing.T) {
	h, logs := loggedHintNode(t, nil)
	m := h.movie(603)
	h.imported(domain.KindMovie, domain.ProtoTorrent, "gone", m.Ref())      // indexer no longer running
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", movieRef(99)) // not a replicated item
	if h.hinted("movie:tmdb:603") || logs.Len() != 0 {
		t.Fatalf("hinted %v, logs %q", h.hinted("movie:tmdb:603"), logs.String())
	}
}

func TestEveryImportedUnitGetsItsHint(t *testing.T) {
	h, _ := loggedHintNode(t, nil)
	a, b, skipped := h.movie(603), h.movie(604), h.movie(605)
	h.importWith(h.clubDownload(a.Ref(), b.Ref(), skipped.Ref()), domain.ImportImported,
		map[domain.ItemRef]string{a.Ref(): "imported", b.Ref(): "upgraded", skipped.Ref(): "skipped"})
	for key, want := range map[string]bool{"movie:tmdb:603": true, "movie:tmdb:604": true, "movie:tmdb:605": false} {
		if got := h.hinted(key); got != want {
			t.Errorf("%s hinted %v, want %v", key, got, want)
		}
	}
}

func TestAKindNoLongerSharedGetsNoHint(t *testing.T) {
	h, _ := loggedHintNode(t, nil)
	h.lib.KnowSeries(1399, map[int]int{1: 1})
	s, _, _ := h.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	h.deliver()
	p := h.cfg.Peers["ee"]
	p.Kinds = []domain.MediaKind{domain.KindMovie}
	h.cfg.Peers["ee"] = p
	eps, _ := h.lib.TV().Episodes(bg, s.ID)
	h.imported(domain.KindTV, domain.ProtoTorrent, "club", eps[0].Ref())
	if hints := h.doc("tv:tmdb:1399").Hints; len(hints) != 0 {
		t.Fatalf("hints %v for a kind no peer shares", hints)
	}
}

func TestARemovedItemGetsNoHint(t *testing.T) {
	h, _ := loggedHintNode(t, nil)
	m := h.movie(603)
	var dots []crdt.Dot
	for d := range h.doc("movie:tmdb:603").Adds {
		dots = append(dots, d)
	}
	rm, _ := h.from("ee").Remove(key2(t, "movie:tmdb:603"), dots)
	h.receive(rm)
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", m.Ref())
	if h.hinted("movie:tmdb:603") {
		t.Fatal("an absent item got a hint")
	}
}

func TestAPublishedHintIsPushed(t *testing.T) {
	h, _ := loggedHintNode(t, nil)
	m := h.movie(603)
	h.clock.Advance(time.Minute) // the add is pushed
	h.s.Settle()
	before := h.clock.Pending()
	h.imported(domain.KindMovie, domain.ProtoTorrent, "club", m.Ref())
	if got := h.clock.Pending(); got != before+1 {
		t.Fatalf("pending timers %d → %d: the hint's push is not scheduled", before, got)
	}
}
