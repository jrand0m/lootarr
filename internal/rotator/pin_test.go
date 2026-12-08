// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/scrape"
	"github.com/jrand0m/lootarr/internal/store"
)

func (e *env) mark(m map[int64]Mark) { e.svc.d.Rescued = func() map[int64]Mark { return m } }

func TestPinMovesThePinnedOnTopInAnyMode(t *testing.T) {
	for _, mode := range []string{ModeOff, ModeDryRun, ModeLive} {
		e := newEnv()
		deadTop(e)
		e.set.Mode = mode
		noQueue, err := e.svc.Pin(t.Context(), []int64{4, 2})
		if err != nil || len(noQueue) != 0 {
			t.Fatal(err, noQueue)
		}
		if want := []string{"top:b", "top:d"}; !slices.Equal(e.client.moves, want) {
			t.Fatalf("%s: %v (the first ends on top)", mode, e.client.moves)
		}
	}
}

func TestPinLeavesATopThatAlreadyMatches(t *testing.T) {
	e := newEnv()
	deadTop(e)
	if _, err := e.svc.Pin(t.Context(), []int64{2, 1}); err != nil || len(e.client.moves) != 0 {
		t.Fatalf("%v %v", err, e.client.moves)
	}
}

func TestPinReportsClientsWithoutAQueue(t *testing.T) {
	e := newEnv()
	e.list = []store.StoredDownload{dl(1, "a"), dl(2, "b")}
	e.client.snaps = []plugin.Snapshot{snap("a", 0, domain.StateDownloading, mib, 0, 1), snap("b", 0, domain.StateQueued, mib, 0, 1)}
	noQueue, err := e.svc.Pin(t.Context(), []int64{1})
	if err != nil || !noQueue[1] || len(e.client.moves) != 0 {
		t.Fatalf("%v %v %v", err, noQueue, e.client.moves)
	}
	e.client.listErr = errBoom
	if noQueue, _ := e.svc.Pin(t.Context(), []int64{1}); noQueue[1] {
		t.Fatal("an unreachable client is not a client without a queue")
	}
	e.listErr = errBoom
	if _, err := e.svc.Pin(t.Context(), []int64{1}); err == nil {
		t.Fatal("list error")
	}
}

func TestLook(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.list = append(e.list, dl(5, "p"), dl(6, "gone"))
	usenet := dl(7, "u")
	usenet.Protocol = domain.ProtoUsenet
	e.list = append(e.list, usenet)
	p := snap("p", 5, domain.StateDownloading, 0, 3*mib, 2)
	p.Private, p.NoMetadata, p.Seeders = true, true, 1
	e.client.snaps = append(e.client.snaps, p, snap("u", 6, domain.StateQueued, mib, 0, 0))
	e.set.Mode = ModeOff
	got, err := e.svc.Look(t.Context(), []int64{1, 3, 5, 6, 7})
	if err != nil {
		t.Fatal(err)
	}
	if s := got[1]; !s.Found || !s.Live.Running || s.Live.QueuePos != 1 || s.ClientID != "a" || s.NoQueue || s.Private {
		t.Fatalf("1: %+v", s)
	}
	if s := got[3]; !s.Found || s.Live.Running || s.Live.Swarm != 50 {
		t.Fatalf("3: %+v", s)
	}
	if s := got[5]; !s.Private || s.Live.Size != 0 || s.Live.Seeders != 1 || s.Live.Downloaded != 3*mib {
		t.Fatalf("5: %+v", s)
	}
	if got[6].Found || len(got) != 4 {
		t.Fatalf("missing and usenet: %+v", got)
	}
	e.client.listErr = errBoom
	if got, _ := e.svc.Look(t.Context(), []int64{1}); got[1].Found {
		t.Fatal("unreachable client")
	}
	e.client.listErr = nil
	e.client.snaps = []plugin.Snapshot{snap("a", 0, domain.StateDownloading, mib, 0, 1)}
	if got, _ := e.svc.Look(t.Context(), []int64{1}); !got[1].Found || !got[1].NoQueue {
		t.Fatalf("no queue: %+v", got[1])
	}
}

func TestBottom(t *testing.T) {
	e := newEnv()
	deadTop(e)
	if err := e.svc.Bottom(t.Context(), 3); err != nil || !slices.Equal(e.client.moves, []string{"bottom:c"}) {
		t.Fatalf("%v %v", err, e.client.moves)
	}
	if err := e.svc.Bottom(t.Context(), 99); err != nil || len(e.client.moves) != 1 {
		t.Fatal("unknown download: nothing")
	}
	e.noClient = true
	if err := e.svc.Bottom(t.Context(), 3); err != nil || len(e.client.moves) != 1 {
		t.Fatal("client gone: nothing")
	}
	e.noClient, e.client.moveErr = false, errBoom
	if err := e.svc.Bottom(t.Context(), 3); err == nil {
		t.Fatal("move error")
	}
}

func TestScrapeNowInAnyMode(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.set.Mode = ModeOff
	priv := snap("p", 5, domain.StateQueued, mib, 0, 0)
	priv.Private = true
	e.list = append(e.list, dl(5, "p"))
	e.client.snaps = append(e.client.snaps, priv)
	e.client.announces = map[string][]string{"a": {"udp://t/announce"}, "b": {"udp://t/announce"}, "p": {"udp://t/announce"}}
	e.sc.counts = map[string]scrape.Count{hash40("a"): {Seeders: 3}}
	got, err := e.svc.ScrapeNow(t.Context(), []int64{1, 2, 5})
	if err != nil || got[1] != (Scraped{Seeders: 3, OK: true}) || got[2] != (Scraped{}) || len(got) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if len(e.sc.asked["udp://t/announce"]) != 2 {
		t.Fatalf("asked %v", e.sc.asked)
	}
	e.sc.asked = nil
	if got, _ := e.svc.ScrapeNow(t.Context(), []int64{5}); len(got) != 0 || e.sc.asked != nil {
		t.Fatal("private torrents are never scraped")
	}
	e.client.listErr = errBoom
	if got, _ := e.svc.ScrapeNow(t.Context(), []int64{1}); len(got) != 0 {
		t.Fatal("unreachable")
	}
	if len(e.st.recs) != 0 {
		t.Fatal("rotation records untouched")
	}
}

func TestHolds(t *testing.T) {
	e := newEnv()
	deadTop(e)
	if id, ok := e.svc.Holds(t.Context(), "qb", []string{"music"}, hash40("C")); !ok || id != "c" || !slices.Equal(e.client.cats, []string{"music"}) {
		t.Fatalf("%q %v", id, ok)
	}
	if id, ok := e.svc.Holds(t.Context(), "qb", nil, "D"); !ok || id != "d" {
		t.Fatalf("client id match: %q %v", id, ok)
	}
	for name, hash := range map[string]string{"absent": hash40("z"), "empty": ""} {
		if _, ok := e.svc.Holds(t.Context(), "qb", nil, hash); ok {
			t.Errorf("%s", name)
		}
	}
	e.client.snaps = append(e.client.snaps, plugin.Snapshot{}) // a torrent without a v1 hash or id yet
	if _, ok := e.svc.Holds(t.Context(), "qb", nil, ""); ok {
		t.Fatal("an empty hash matched a torrent without one")
	}
	e.client.listErr = errBoom
	if _, ok := e.svc.Holds(t.Context(), "qb", nil, hash40("c")); ok {
		t.Fatal("list error")
	}
	e.noClient = true
	if _, ok := e.svc.Holds(t.Context(), "qb", nil, hash40("c")); ok {
		t.Fatal("no client")
	}
}

func TestTickLeadsWithThePinned(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.mark(map[int64]Mark{1: {PinnedAt: t0.Add(-time.Minute)}})
	if err := e.svc.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e.st.recs[1].Phase != rotation.Main || e.client.moves[len(e.client.moves)-1] != "top:a" {
		t.Fatalf("%+v %v", e.st.recs[1], e.client.moves)
	}
}

func TestDownplaySkipsThePinned(t *testing.T) {
	e := newEnv()
	e.list = []store.StoredDownload{dl(1, "a"), dl(2, "b"), dl(3, "c"), dl(4, "d")}
	slow := func(h string, pos int) plugin.Snapshot {
		sn := snap(h, pos, domain.StateDownloading, 100*mib, mib, 0)
		sn.Speed = 10
		return sn
	}
	e.client.snaps = []plugin.Snapshot{slow("a", 1), slow("b", 2), snap("c", 3, domain.StateQueued, mib, 0, 9), snap("d", 4, domain.StateQueued, mib, 0, 9)}
	e.mark(map[int64]Mark{1: {PinnedAt: t0}})
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || res.Downplayed != 1 || res.Clients[0].Downplayed[0].ID != 2 {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestDeadReleaseSkipsPinnedAndKept(t *testing.T) {
	for _, m := range []Mark{{PinnedAt: t0}, {Kept: true}} {
		e := newEnv()
		deadTop(e)
		e.st.recs[1] = deadRecord(1)
		e.mark(map[int64]Mark{1: m})
		rule := e.svc.DeadReleaseRule()
		if cands, err := rule.Find(t.Context()); err != nil || len(cands) != 0 {
			t.Fatalf("%+v: %v %+v", m, err, cands)
		}
		e.mark(map[int64]Mark{})
		cands, _ := rule.Find(t.Context())
		e.mark(map[int64]Mark{1: m})
		if ok, _ := rule.Recheck(context.Background(), cands[0]); ok {
			t.Fatalf("%+v: recheck", m)
		}
	}
}
