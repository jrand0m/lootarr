// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

func (p *heldPeer) questions() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.asked)
}

func (g *grabber) grabs() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.grabbed)
}

// listedNode is a backfilling node whose movies tmdbs are listed while no
// transfer slot is free, so nothing was asked for yet.
func listedNode(t *testing.T, peer *heldPeer, g *grabber, tmdbs ...int64) *node {
	t.Helper()
	n := heldNode(t, peer, g, fedtest.NewFiles())
	n.cfg.Transfers.MaxDownloads = 0
	n.start()
	for _, id := range tmdbs {
		if _, _, err := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: id}); err != nil {
			t.Fatal(err)
		}
	}
	n.deliver()
	n.s.Settle()
	return n
}

func (n *node) pass() {
	n.t.Helper()
	if err := n.s.Backfill(bg); err != nil {
		n.t.Fatal(err)
	}
	n.s.Settle()
}

func backfillKeys(t *testing.T, st store.Federation, state string) []string {
	t.Helper()
	rows, err := st.BackfillIn(bg, state)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range rows {
		out = append(out, b.ItemKey+"|"+b.Unit)
	}
	slices.Sort(out)
	return out
}

func TestTheWantedListLeavesOutUnitsWithFilesAndUnmonitoredOnes(t *testing.T) {
	peer, g, files := &heldPeer{}, &grabber{}, fedtest.NewFiles()
	n := heldNode(t, peer, g, files)
	n.cfg.Transfers.MaxDownloads = 0 // list only
	n.lib.KnowSeries(1399, map[int]int{1: 3})
	n.lib.KnowArtist(artist, albumA, albumB)
	n.start()
	held, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	files.Add(held.Ref(), "/m/603.mkv", "hd")
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 604})
	sr, _, _ := n.lib.TV().Add(bg, tv.AddRequest{TMDBID: 1399})
	eps, _ := n.lib.TV().Episodes(bg, sr.ID)
	files.Add(eps[1].Ref(), "/t/e2.mkv", "hd")
	if _, err := n.lib.TV().SetEpisodesMonitored(bg, []int64{eps[2].ID}, false); err != nil {
		t.Fatal(err)
	}
	ar, _, _ := n.lib.Music().Add(bg, music.AddRequest{MBID: artist})
	albums, _ := n.lib.Music().Albums(bg, ar.ID)
	if _, err := n.lib.Music().SetAlbumsMonitored(bg, []int64{albums[1].ID}, false); err != nil {
		t.Fatal(err)
	}
	n.deliver()
	n.s.Settle()
	want := []string{"movie:tmdb:604|", "music:mb:" + artist + "|" + albumA, "tv:tmdb:1399|S01E01"}
	if got := backfillKeys(t, n.st, store.BackfillPending); !slices.Equal(got, want) {
		t.Fatalf("listed %v\nwant   %v", got, want)
	}
}

func TestTheWantedListIsRebuiltEveryHour(t *testing.T) {
	peer, g := &heldPeer{}, &grabber{}
	n := heldNode(t, peer, g, fedtest.NewFiles())
	n.cfg.Transfers.MaxDownloads = 0 // list only
	n.start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 601})
	later, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 602})
	off, on := false, true
	_, _ = n.lib.Movies().Update(bg, later.ID, movies.Patch{Monitored: &off})
	n.deliver()
	n.s.Settle()
	if got := n.backfillAll(); !slices.Equal(got, []string{"movie:tmdb:601|"}) {
		t.Fatalf("listed %v", got)
	}
	// an edit makes 602 wanted: the next list, an hour after the last, picks it up
	_, _ = n.lib.Movies().Update(bg, later.ID, movies.Patch{Monitored: &on})
	n.deliver()
	n.s.Settle()
	n.clock.Advance(time.Hour - time.Second)
	n.pass()
	if slices.Contains(n.backfillAll(), "movie:tmdb:602|") {
		t.Fatal("listed again before the hour is up")
	}
	n.clock.Advance(time.Second)
	n.pass()
	if !slices.Contains(n.backfillAll(), "movie:tmdb:602|") {
		t.Fatalf("not listed again after an hour: %v", n.backfillAll())
	}
}

// backfillAll lists every unit on the backfill list, whatever its state.
func (n *node) backfillAll() []string {
	var out []string
	for _, st := range []string{store.BackfillPending, store.BackfillFetching, store.BackfillAbsent, store.BackfillDone, store.BackfillFailed} {
		out = append(out, backfillKeys(n.t, n.st, st)...)
	}
	return out
}

func TestOneFreeSlotTakesOneUnit(t *testing.T) {
	peer, g := &heldPeer{}, &grabber{}
	n := listedNode(t, peer, g, 601, 602)
	n.cfg.Transfers.MaxDownloads = 1
	n.pass()
	if got := g.grabs(); len(got) != 1 {
		t.Fatalf("one slot: %v", got)
	}
}

func TestAPassThatCannotCountTheRunningTransfersAsksForNothing(t *testing.T) {
	peer, g := &heldPeer{}, &grabber{}
	n := listedNode(t, peer, g, 601)
	if err := n.db.Write(bg, func(tx *sql.Tx) error { _, err := tx.Exec("DROP TABLE fed_transfers"); return err }); err != nil {
		t.Fatal(err)
	}
	n.cfg.Transfers.MaxDownloads = 10
	if err := n.s.Backfill(bg); err == nil {
		t.Fatal("the failed count is reported")
	}
	if got := peer.questions(); len(got) != 0 {
		t.Fatalf("asked %v", got)
	}
}

// stoppedClock is a transfer clock whose waits end at once, as on shutdown.
type stoppedClock struct{}

func (stoppedClock) Now() time.Time { return time.Now() }

func (stoppedClock) Sleep(context.Context, time.Duration) error { return context.Canceled }

func TestTheFirstQuestionsGoAtOnceAndAStoppedPaceEndsThePass(t *testing.T) {
	peer, g := &heldPeer{}, &grabber{}
	n := heldNode(t, peer, g, fedtest.NewFiles())
	held := n.deps
	n.deps = func(d *federation.Deps) { held(d); d.TransferClock = stoppedClock{} }
	n.cfg.Transfers.MaxDownloads = 0
	n.start()
	for id := int64(601); id <= 612; id++ {
		_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: id})
	}
	n.deliver()
	n.s.Settle()
	n.cfg.Transfers.MaxDownloads = 20
	n.pass()
	if got := peer.questions(); len(got) != 10 {
		t.Fatalf("the burst of 10 goes at once, the paced rest stops: %v", got)
	}
}

func TestABusyPeerHoldsBackTheRestOfThePass(t *testing.T) {
	peer, g := &heldPeer{busy: []string{"movie:tmdb:601"}}, &grabber{}
	n := listedNode(t, peer, g, 601, 602)
	n.cfg.Transfers.MaxDownloads = 10
	n.pass()
	if got := peer.questions(); !slices.Equal(got, []string{"movie:tmdb:601|"}) {
		t.Fatalf("asked %v", got)
	}
}

func TestAUnitImportedMeanwhileLeavesTheListAndTheNextIsAsked(t *testing.T) {
	peer, g, files := &heldPeer{}, &grabber{}, fedtest.NewFiles()
	n := heldNode(t, peer, g, files)
	n.cfg.Transfers.MaxDownloads = 0
	n.start()
	first, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 601})
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 602})
	n.deliver()
	n.s.Settle()
	files.Add(first.Ref(), "/m/601.mkv", "hd")
	n.cfg.Transfers.MaxDownloads = 10
	n.pass()
	if got := peer.questions(); !slices.Equal(got, []string{"movie:tmdb:602|"}) {
		t.Fatalf("asked %v", got)
	}
	if got := n.backfillAll(); slices.Contains(got, "movie:tmdb:601|") {
		t.Fatalf("still listed: %v", got)
	}
}

func TestAnImportedPeerTransferMarksItsUnitDone(t *testing.T) {
	peer, g, q := &heldPeer{}, &grabber{}, fedtest.NewQueue()
	n := heldNode(t, peer, g, fedtest.NewFiles())
	held := n.deps
	n.deps = func(d *federation.Deps) { held(d); d.Queue = q }
	n.start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 601})
	n.deliver()
	n.s.Settle()
	if len(g.jobs) != 1 {
		t.Fatalf("jobs %v", g.jobs)
	}
	id := q.Put(store.StoredDownload{Download: domain.Download{Downloader: federation.PeerDownloader, DownloadID: g.jobs[0],
		Protocol: domain.ProtoPeer, Kind: domain.KindMovie, State: domain.StateImported}}, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{m.Ref()}})
	n.clock.Advance(time.Minute)
	n.s.OnQueueEvent(bg, domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: domain.ImportOutcome{DownloadID: id, Status: domain.ImportImported}}})
	n.s.Settle()
	rows, _ := n.st.BackfillIn(bg, store.BackfillDone)
	if len(rows) != 1 || rows[0].ItemKey != "movie:tmdb:601" || !rows[0].DoneAt.Equal(n.clock.Now()) || rows[0].Size != 700 {
		t.Fatalf("done %+v", rows)
	}
}

func TestTheHourRateCountsUnitsDoneInTheLastHour(t *testing.T) {
	n := newNode(t, nil).start()
	now := n.clock.Now()
	if err := n.st.PutExperiment(bg, store.FedExperiment{Peer: "ee", Kind: "movie", StartedAt: now.Add(-2 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	b := store.FedBackfill{Peer: "ee", ItemKey: "movie:tmdb:601", Kind: "movie", State: store.BackfillPending}
	_ = n.st.AddBackfill(bg, b)
	b.State, b.Size, b.DoneAt = store.BackfillDone, 7200, now.Add(-30*time.Minute)
	_ = n.st.SetBackfill(bg, b)
	list, err := n.s.Experiments(bg)
	if err != nil || len(list) != 1 || list[0].HourRate != 2 || list[0].Rate != 1 {
		t.Fatalf("%+v %v", list, err)
	}
}

func TestRestartingABackfillAsksForTheMissingUnitsAgainAtOnce(t *testing.T) {
	peer, g := &heldPeer{lacks: []string{"movie:tmdb:601"}}, &grabber{}
	n := heldNode(t, peer, g, fedtest.NewFiles())
	n.start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 601})
	n.deliver()
	n.s.Settle()
	if got := backfillKeys(t, n.st, store.BackfillAbsent); !slices.Equal(got, []string{"movie:tmdb:601|"}) {
		t.Fatalf("absent %v", got)
	}
	peer.mu.Lock()
	peer.lacks = nil
	peer.mu.Unlock()
	n.clock.Advance(time.Minute)
	if err := n.s.StartExperiment(bg, "ee", domain.KindMovie); err != nil {
		t.Fatal(err)
	}
	n.s.Settle()
	if got := g.grabs(); len(got) != 1 {
		t.Fatalf("the restart fetches the unit the peer now holds: %v", got)
	}
	list, _ := n.s.Experiments(bg)
	i := slices.IndexFunc(list, func(e federation.ExperimentView) bool { return e.Kind == domain.KindMovie })
	if i < 0 || !list[i].StartedAt.Equal(n.clock.Now()) {
		t.Fatalf("the clock restarts: %+v", list)
	}
}

func TestAKindThatStartsBackfillingGetsItsClockAndTheOthersKeepTheirs(t *testing.T) {
	peer, g := &heldPeer{}, &grabber{}
	n := heldNode(t, peer, g, fedtest.NewFiles())
	sharing(domain.KindMovie)(&n.cfg)
	n.start()
	n.pass()
	first := n.clock.Now()
	n.clock.Advance(time.Minute)
	sharing(domain.KindMovie, domain.KindTV, domain.KindMusic)(&n.cfg)
	n.pass()
	list, err := n.s.Experiments(bg)
	if err != nil {
		t.Fatal(err)
	}
	started := map[domain.MediaKind]time.Time{}
	for _, e := range list {
		started[e.Kind] = e.StartedAt
	}
	now := n.clock.Now()
	if len(started) != 3 || !started[domain.KindMovie].Equal(first) || !started[domain.KindTV].Equal(now) || !started[domain.KindMusic].Equal(now) {
		t.Fatalf("started %v", started)
	}
}
