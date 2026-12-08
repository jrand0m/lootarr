// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/store"
)

const kib = 1024

type pubs struct{ events []domain.Event }

func (p *pubs) Publish(ev domain.Event) (domain.Event, error) {
	p.events = append(p.events, ev)
	return ev, nil
}

func running(hash string, pos int, speed int64) plugin.Snapshot {
	sn := snap(hash, pos, domain.StateDownloading, 100*mib, 10*mib, 5)
	sn.Speed = speed
	return sn
}

// window: a client running a (fast), b (0 B/s, stalled), c (100 KiB/s);
// d, e, f wait in the queue, e first in line.
func window(e *env) *pubs {
	e.list = []store.StoredDownload{dl(1, "a"), dl(2, "b"), dl(3, "c"), dl(4, "d"), dl(5, "e"), dl(6, "f")}
	e.client.snaps = []plugin.Snapshot{running("a", 1, 900*kib), snap("b", 2, domain.StateStalled, 100*mib, 0, 0),
		running("c", 3, 100*kib), snap("d", 6, domain.StateQueued, 100*mib, 0, 9),
		snap("e", 4, domain.StateQueued, 100*mib, 0, 9), snap("f", 5, domain.StateQueued, 100*mib, 0, 9)}
	p := &pubs{}
	e.svc.d.Pub = p
	return p
}

func TestDownplaySendsStalledDownAndNextInLineUp(t *testing.T) {
	e := newEnv()
	p := window(e)
	e.st.recs[9] = rotation.Record{DownloadID: 9, Phase: rotation.Waiting, DownplayedAt: t0.Add(-time.Hour)}
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"bottom:b", "bottom:c", "top:f", "top:e"}; !slices.Equal(e.client.moves, want) {
		t.Fatalf("moves %v, want %v", e.client.moves, want)
	}
	if res.Downplayed != 2 || res.Promoted != 2 || res.ThresholdKiB != 500 || res.DryRun || len(res.Clients) != 1 {
		t.Fatalf("%+v", res)
	}
	c := res.Clients[0]
	if c.Downloader != "qb" || c.Skipped != "" || c.Downplayed[0] != (Moved{ID: 2, Title: "tb", Position: 2}) ||
		c.Downplayed[1] != (Moved{ID: 3, Title: "tc", Speed: 100 * kib, Position: 3}) || c.Promoted[0].ID != 5 || c.Promoted[1].ID != 6 {
		t.Fatalf("%+v", c)
	}
	if r := e.st.recs[2]; r.Phase != rotation.Waiting || !r.DownplayedAt.Equal(t0) || r.Trials != 1 {
		t.Fatalf("downplayed %+v", r)
	}
	if r := e.st.recs[5]; r.Phase != rotation.Main || !r.TrialStart.Equal(t0) {
		t.Fatalf("promoted %+v", r)
	}
	if _, ok := e.st.recs[1]; ok {
		t.Fatal("untouched downloads get no record")
	}
	if r := e.st.recs[9]; !r.DownplayedAt.IsZero() {
		t.Fatal("a new run replaces the old marks")
	}
	if len(p.events) != 1 || p.events[0].Type != domain.EvQueueDownplayed || p.events[0].Actor != "user" {
		t.Fatalf("%+v", p.events)
	}
	if got, ok := p.events[0].Data.(downplayedEvent); !ok || got.Downplayed != 2 || got.Title != "Downplayed 2 · moved up 2" ||
		got.Message != "downplayed 2, moved up 2 (below 500 KiB/s)" {
		t.Fatalf("%+v", p.events[0].Data)
	}
}

func TestDownplayDryRunChangesNothing(t *testing.T) {
	e := newEnv()
	p := window(e)
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{DryRun: true, ThresholdKiB: 50})
	if err != nil || len(e.client.moves) != 0 || len(e.st.recs) != 0 || len(p.events) != 0 {
		t.Fatalf("%v %v %v %v", err, e.client.moves, e.st.recs, p.events)
	}
	// 100 KiB/s is above a 50 KiB/s threshold
	if !res.DryRun || res.ThresholdKiB != 50 || res.Downplayed != 1 || res.Promoted != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestDownplayThresholdBounds(t *testing.T) {
	e := newEnv()
	window(e)
	for _, kib := range []int{-1, MaxThresholdKiB + 1} {
		if _, err := e.svc.Downplay(t.Context(), DownplayRequest{ThresholdKiB: kib}); !errors.Is(err, ErrThreshold) {
			t.Fatalf("%d: %v", kib, err)
		}
	}
	for _, kib := range []int{1, MaxThresholdKiB} {
		if _, err := e.svc.Downplay(t.Context(), DownplayRequest{ThresholdKiB: kib, DryRun: true}); err != nil {
			t.Fatalf("%d: %v", kib, err)
		}
	}
}

func TestDownplayNothingStalledSendsNothing(t *testing.T) {
	e := newEnv()
	p := window(e)
	e.client.snaps = e.client.snaps[:1]
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || len(e.client.moves) != 0 || res.Downplayed != 0 || len(p.events) != 0 || len(e.st.recs) != 0 {
		t.Fatalf("%v %v %+v %v", err, e.client.moves, res, p.events)
	}
}

func TestDownplaySkipsTopMovesAlreadyInPlace(t *testing.T) {
	e := newEnv()
	window(e)
	e.client.snaps[4].QueuePos, e.client.snaps[0].QueuePos = 1, 4 // e first in line holds the top already
	e.client.snaps = slices.Delete(e.client.snaps, 2, 3)          // only b is stalled
	if _, err := e.svc.Downplay(t.Context(), DownplayRequest{}); err != nil || !slices.Equal(e.client.moves, []string{"bottom:b"}) {
		t.Fatalf("%v %v", err, e.client.moves)
	}
}

func TestDownplaySkipsClientsAndNamesThem(t *testing.T) {
	e := newEnv()
	p := window(e)
	e.client.listErr = errBoom
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || len(res.Clients) != 1 || res.Clients[0].Skipped != SkipUnreachable || len(p.events) != 1 {
		t.Fatalf("%v %+v %v", err, res, p.events)
	}
	e.client.listErr = nil
	for i := range e.client.snaps {
		e.client.snaps[i].QueuePos = 0
	}
	if res, _ := e.svc.Downplay(t.Context(), DownplayRequest{}); res.Clients[0].Skipped != SkipNoQueue || len(e.client.moves) != 0 {
		t.Fatalf("%+v", res)
	}
	e.noClient = true
	if res, _ := e.svc.Downplay(t.Context(), DownplayRequest{}); res.Clients[0].Skipped != SkipUnreachable {
		t.Fatalf("%+v", res)
	}
}

func TestDownplayLeavesOutWhatItMustNotTouch(t *testing.T) {
	e := newEnv()
	window(e)
	e.list[1].Held = true // b
	e.list[2].Kind = domain.KindMovie
	e.modes = func(k domain.MediaKind) domain.KindMode {
		if k == domain.KindMovie {
			return domain.ModeShadow
		}
		return domain.ModeActive
	}
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || res.Downplayed != 0 || len(e.client.moves) != 0 {
		t.Fatalf("%v %+v %v", err, res, e.client.moves)
	}
}

func TestDownplayFailedMovesAreLeftOut(t *testing.T) {
	e := newEnv()
	window(e)
	e.client.moveErr = errBoom
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || res.Downplayed != 0 || res.Promoted != 0 || len(e.st.recs) != 0 || len(e.client.moves) != 4 {
		t.Fatalf("%v %+v %v %v", err, res, e.st.recs, e.client.moves)
	}
	if !strings.Contains(e.logs.String(), "queue move failed") {
		t.Fatal("logged")
	}
}

func TestDownplayStoreErrors(t *testing.T) {
	e := newEnv()
	window(e)
	e.st.allErr = errBoom
	if _, err := e.svc.Downplay(t.Context(), DownplayRequest{}); err == nil {
		t.Fatal("records unreadable")
	}
	e.st.allErr, e.listErr = nil, errBoom
	if _, err := e.svc.Downplay(t.Context(), DownplayRequest{}); err == nil {
		t.Fatal("downloads unreadable")
	}
	e.listErr, e.st.saveErr = nil, errBoom
	if _, err := e.svc.Downplay(t.Context(), DownplayRequest{}); err == nil {
		t.Fatal("save failed")
	}
}

// A live rotation keeps what a downplay did: the promoted stay on top, the
// downplayed wait.
func TestLiveRotationKeepsTheDownplay(t *testing.T) {
	e := newEnv()
	window(e)
	e.set.Band, e.set.ProbeShare = 3, 0.34 // two main slots, one probe
	if _, err := e.svc.Downplay(t.Context(), DownplayRequest{}); err != nil {
		t.Fatal(err)
	}
	// the client applied the moves: e, f on top, then a; b, c at the bottom
	at := map[string]int{"e": 1, "f": 2, "a": 3, "d": 4, "b": 5, "c": 6}
	for i := range e.client.snaps {
		sn := &e.client.snaps[i]
		sn.QueuePos = at[sn.DownloadID]
		sn.State, sn.Speed = domain.StateQueued, 0
		if sn.QueuePos <= 3 {
			sn.State, sn.Speed = domain.StateDownloading, 300*kib
		}
	}
	e.client.moves = nil
	e.now = e.now.Add(time.Minute)
	if err := e.svc.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, m := range e.client.moves {
		if m == "top:b" || m == "top:c" || m == "bottom:e" || m == "bottom:f" {
			t.Fatalf("rotation undid the downplay: %v", e.client.moves)
		}
	}
	if e.st.recs[5].Phase != rotation.Main || e.st.recs[6].Phase != rotation.Main || e.st.recs[2].Phase != rotation.Waiting {
		t.Fatalf("%+v", e.st.recs)
	}
	// a promoted download that stays under the floor for the main grace waits like any main
	for i := range e.client.snaps {
		if e.client.snaps[i].DownloadID == "f" {
			e.client.snaps[i].Speed = 0
		}
	}
	for range 16 {
		e.now = e.now.Add(time.Minute)
		_ = e.svc.Tick(t.Context())
	}
	if r := e.st.recs[6]; r.Phase != rotation.Waiting {
		t.Fatalf("stalled promoted main: %+v", r)
	}
}

func TestOrderListsPositionsAndMarks(t *testing.T) {
	e := newEnv()
	window(e)
	usenet := dl(7, "u")
	usenet.Protocol = domain.ProtoUsenet
	held := dl(8, "h")
	held.Held = true
	other := dl(9, "x")
	other.Downloader = "zz"
	e.list = append(e.list, usenet, held, other)
	e.client.snaps = append(e.client.snaps, snap("h", 7, domain.StateQueued, mib, 0, 1))
	e.st.recs[2] = rotation.Record{DownloadID: 2, Phase: rotation.Waiting, DownplayedAt: t0} // b runs (stalled): not marked
	e.st.recs[4] = rotation.Record{DownloadID: 4, Phase: rotation.Waiting, DownplayedAt: t0} // d waits: marked
	e.st.recs[5] = rotation.Record{DownloadID: 5, Phase: rotation.Main, DownplayedAt: t0}    // e promoted since: not marked
	e.st.recs[6] = rotation.Record{DownloadID: 6, Phase: rotation.Waiting}                   // never downplayed
	e.client.snaps[0].QueuePos = 0                                                           // a outside the queue
	o, err := e.svc.Order(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []OrderItem{{ID: 2, Position: 2}, {ID: 3, Position: 3}, {ID: 4, Position: 6, Downplayed: true},
		{ID: 5, Position: 4}, {ID: 6, Position: 5}, {ID: 8, Position: 7}}
	if !slices.Equal(o.Items, want) {
		t.Fatalf("%+v", o.Items)
	}
	// the fake answers every key with the same client; a missing client is unreachable
	if len(o.Clients) != 2 || o.Clients[0] != (OrderClient{Downloader: "qb", Queue: true}) {
		t.Fatalf("%+v", o.Clients)
	}
	e.noClient = true
	if o, _ := e.svc.Order(t.Context()); len(o.Items) != 0 || o.Clients[0] != (OrderClient{Downloader: "qb", Reason: SkipUnreachable}) {
		t.Fatalf("%+v", o)
	}
}

func TestOrderErrors(t *testing.T) {
	e := newEnv()
	window(e)
	e.st.allErr = errBoom
	if _, err := e.svc.Order(t.Context()); err == nil {
		t.Fatal("records unreadable")
	}
	e.st.allErr, e.listErr = nil, errBoom
	if _, err := e.svc.Order(t.Context()); err == nil {
		t.Fatal("downloads unreadable")
	}
	e.listErr, e.list = nil, nil
	if o, err := e.svc.Order(t.Context()); err != nil || o.Items == nil || o.Clients == nil {
		t.Fatalf("empty lists, not null: %+v %v", o, err)
	}
}

func TestUnmarkClearsTheMark(t *testing.T) {
	e := newEnv()
	e.st.recs[4] = rotation.Record{DownloadID: 4, Phase: rotation.Waiting, Trials: 2, DownplayedAt: t0}
	e.svc.Unmark(t.Context(), 4)
	if r := e.st.recs[4]; !r.DownplayedAt.IsZero() || r.Trials != 2 {
		t.Fatalf("%+v", r)
	}
	e.st.recs[5] = rotation.Record{DownloadID: 5, Phase: rotation.Waiting}
	e.st.saveErr = errBoom
	e.svc.Unmark(t.Context(), 5) // nothing to clear: nothing written
	e.svc.Unmark(t.Context(), 99)
	if strings.Contains(e.logs.String(), "unmark") {
		t.Fatal(e.logs.String())
	}
	e.st.recs[6] = rotation.Record{DownloadID: 6, DownplayedAt: t0}
	e.svc.Unmark(t.Context(), 6)
	if !strings.Contains(e.logs.String(), "downplay: unmark failed") {
		t.Fatal("save error logged")
	}
	e.st.saveErr, e.st.allErr = nil, errBoom
	e.st.recs[7] = rotation.Record{DownloadID: 7, DownplayedAt: t0}
	e.svc.Unmark(t.Context(), 7)
	if !e.st.recs[7].DownplayedAt.Equal(t0) || strings.Count(e.logs.String(), "unmark failed") != 2 {
		t.Fatal("read error logged, nothing written")
	}
}

func TestDownplayThreshold(t *testing.T) {
	for _, tc := range []struct {
		in, want int
		err      error
	}{{0, 500, nil}, {1, 1, nil}, {MaxThresholdKiB, MaxThresholdKiB, nil}, {-1, 0, ErrThreshold}, {MaxThresholdKiB + 1, 0, ErrThreshold}} {
		if got, err := (DownplayRequest{ThresholdKiB: tc.in}).threshold(); got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%d: %d %v", tc.in, got, err)
		}
	}
}

func TestDownplaySummary(t *testing.T) {
	r := DownplayResult{ThresholdKiB: 500, Downplayed: 2, Promoted: 1, Clients: []ClientDownplay{{Downloader: "qb"}}}
	if got := r.Summary(); got != "downplayed 2, moved up 1 (below 500 KiB/s)" {
		t.Fatal(got)
	}
	r.Clients = append(r.Clients, ClientDownplay{Downloader: "sab", Skipped: SkipNoQueue})
	if got := r.Summary(); got != "downplayed 2, moved up 1 (below 500 KiB/s); skipped sab: no queue" {
		t.Fatal(got)
	}
	r.DryRun = true
	r.Clients = append(r.Clients, ClientDownplay{Downloader: "x", Skipped: SkipUnreachable})
	if got := r.Summary(); got != "dry run: would downplay 2, move up 1 (below 500 KiB/s); skipped sab: no queue, x: unreachable" {
		t.Fatal(got)
	}
}

// One download downplayed and nothing to promote is still a run worth
// recording; an old mark on a download downplayed again is replaced.
func TestDownplayOneWithNothingWaiting(t *testing.T) {
	e := newEnv()
	p := window(e)
	e.client.snaps = e.client.snaps[:2] // a fast, b stalled; nothing waits
	e.st.recs[2] = rotation.Record{DownloadID: 2, Phase: rotation.Waiting, DownplayedAt: t0.Add(-time.Hour)}
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || res.Downplayed != 1 || res.Promoted != 0 || len(p.events) != 1 {
		t.Fatalf("%v %+v %v", err, res, p.events)
	}
	if r := e.st.recs[2]; !r.DownplayedAt.Equal(t0) {
		t.Fatalf("new mark: %+v", r)
	}
}

func TestDownplayWithoutPublisher(t *testing.T) {
	e := newEnv()
	window(e)
	d := e.svc.d
	d.Pub = nil // no publisher wired: events are dropped
	e.svc = New(d)
	if res, err := e.svc.Downplay(t.Context(), DownplayRequest{}); err != nil || res.Downplayed != 2 {
		t.Fatalf("%v %+v", err, res)
	}
}
