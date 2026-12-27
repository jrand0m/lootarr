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
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/scrape"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

const mib = 1 << 20

// deadTop: two dead torrents on top, two healthy ones queued below.
func deadTop(e *env) {
	e.list = []store.StoredDownload{dl(1, "a"), dl(2, "b"), dl(3, "c"), dl(4, "d")}
	e.client.snaps = []plugin.Snapshot{
		snap("a", 1, domain.StateStalled, 100*mib, 0, 0), snap("b", 2, domain.StateStalled, 100*mib, 0, 0),
		snap("c", 3, domain.StateQueued, 100*mib, 0, 50), snap("d", 4, domain.StateQueued, 100*mib, 0, 900)}
}

func TestOffDoesNothing(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.set.Mode = ModeOff
	if err := e.svc.Tick(t.Context()); err != nil || len(e.client.moves) != 0 || len(e.st.recs) != 0 {
		t.Fatalf("%v %v %v", err, e.client.moves, e.st.recs)
	}
	if err := e.svc.Scrape(t.Context()); err != nil || e.sc.asked != nil {
		t.Fatal("scrape off")
	}
}

func TestFirstTickProbesBestCandidates(t *testing.T) {
	e := newEnv()
	deadTop(e)
	if err := e.svc.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	// band 2, nothing proven: both slots run trials, most seeders first
	if want := []string{"top:c", "top:d"}; !slices.Equal(e.client.moves, want) {
		t.Fatalf("%v", e.client.moves)
	}
	if e.st.recs[4].Phase != rotation.Probe || e.st.recs[3].Phase != rotation.Probe || e.st.recs[1].Phase != rotation.Waiting {
		t.Fatalf("%+v", e.st.recs)
	}
	if !slices.Equal(e.client.cats, []string{"music"}) {
		t.Fatalf("categories %v", e.client.cats)
	}
}

func TestDryRunPlansWithoutMoving(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.set.Mode = ModeDryRun
	if err := e.svc.Tick(t.Context()); err != nil || len(e.client.moves) != 0 || e.st.recs[4].Phase != rotation.Probe {
		t.Fatalf("%v %v %+v", err, e.client.moves, e.st.recs[4])
	}
}

func TestNoMoveWhenTopAlreadyPlanned(t *testing.T) {
	e := newEnv()
	deadTop(e)
	_ = e.svc.Tick(t.Context())
	e.client.moves = nil
	e.client.snaps[0].QueuePos, e.client.snaps[2].QueuePos = 3, 2
	e.client.snaps[1].QueuePos, e.client.snaps[3].QueuePos = 4, 1
	e.client.snaps = append(e.client.snaps, snap("done", 0, domain.StateCompleted, mib, mib, 0))
	e.now = e.now.Add(time.Minute)
	if err := e.svc.Tick(t.Context()); err != nil || len(e.client.moves) != 0 {
		t.Fatalf("%v %v", err, e.client.moves)
	}
}

func TestSlowTrialGoesToBottom(t *testing.T) {
	e := newEnv()
	deadTop(e)
	_ = e.svc.Tick(t.Context())
	e.client.snaps[2].State, e.client.snaps[3].State = domain.StateDownloading, domain.StateDownloading
	e.client.snaps[3].Downloaded = 50 * mib
	e.now = e.now.Add(11 * time.Minute)
	e.client.moves = nil
	if err := e.svc.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e.st.recs[3].Phase != rotation.Waiting || e.st.recs[4].Phase != rotation.Main {
		t.Fatalf("%+v %+v", e.st.recs[3], e.st.recs[4])
	}
	if !slices.Contains(e.client.moves, "bottom:c") {
		t.Fatalf("%v", e.client.moves)
	}
}

func TestSkipsWhatItMustNotTouch(t *testing.T) {
	e := newEnv()
	held := dl(1, "a")
	held.Held = true
	usenet := dl(2, "b")
	usenet.Protocol = domain.ProtoUsenet
	shadow := dl(3, "c")
	shadow.Kind = domain.KindMovie
	e.modes = func(k domain.MediaKind) domain.KindMode {
		if k == domain.KindMovie {
			return domain.ModeShadow
		}
		return domain.ModeActive
	}
	paused, failing, missing := dl(4, "d"), dl(5, "e"), dl(6, "f")
	e.list = []store.StoredDownload{held, usenet, shadow, paused, failing, missing}
	ps := snap("d", 1, domain.StateQueued, mib, 0, 9)
	ps.Paused = true
	es := snap("e", 2, domain.StateStalled, mib, 0, 9)
	es.Error = "disk full"
	e.client.snaps = []plugin.Snapshot{snap("a", 3, domain.StateQueued, mib, 0, 9), ps, es}
	if err := e.svc.Tick(t.Context()); err != nil || len(e.client.moves) != 0 || len(e.st.recs) != 0 {
		t.Fatalf("%v %v %+v", err, e.client.moves, e.st.recs)
	}
}

func TestClientWithoutQueueOrListingIsSkipped(t *testing.T) {
	e := newEnv()
	deadTop(e)
	for i := range e.client.snaps {
		e.client.snaps[i].QueuePos = 0
	}
	_ = e.svc.Tick(t.Context())
	if len(e.client.moves) != 0 || len(e.st.recs) != 0 {
		t.Fatal("no queue positions: no rotation")
	}
	e.client.snaps[0].QueuePos = 1
	if _ = e.svc.Tick(t.Context()); len(e.st.recs) == 0 {
		t.Fatal("one torrent at position 1 is a queue")
	}
	e.st.recs, e.client.moves = map[int64]rotation.Record{}, nil
	deadTop(e)
	e.client.listErr = errBoom
	_ = e.svc.Tick(t.Context())
	e.noClient = true
	_ = e.svc.Tick(t.Context())
	if len(e.client.moves) != 0 || len(e.st.recs) != 0 {
		t.Fatal("listing failed or client gone")
	}
}

func TestMoveErrorsAreLoggedNotFatal(t *testing.T) {
	e := newEnv()
	deadTop(e)
	if _ = e.svc.Tick(t.Context()); strings.Contains(e.logs.String(), "queue move failed") {
		t.Fatal("a move that worked is not a failure")
	}
	deadTop(e)
	e.st.recs = map[int64]rotation.Record{}
	e.client.moves, e.client.moveErr = nil, errBoom
	if err := e.svc.Tick(t.Context()); err != nil || len(e.client.moves) != 2 || !strings.Contains(e.logs.String(), "queue move failed") {
		t.Fatalf("%v %v", err, e.client.moves)
	}
}

func TestStoreAndListErrors(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.st.allErr = errBoom
	if err := e.svc.Tick(t.Context()); err == nil {
		t.Fatal("records unreadable")
	}
	e.st.allErr, e.listErr = nil, errBoom
	if err := e.svc.Tick(t.Context()); err == nil {
		t.Fatal("downloads unreadable")
	}
	e.listErr, e.st.saveErr = nil, errBoom
	if err := e.svc.Tick(t.Context()); err == nil {
		t.Fatal("save failed")
	}
}

func TestStaleRecordsDropped(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.st.recs[99] = rotation.Record{DownloadID: 99}
	_ = e.svc.Tick(t.Context())
	if _, ok := e.st.recs[99]; ok || !slices.Equal(e.st.deleted, []int64{99}) {
		t.Fatalf("%v", e.st.deleted)
	}
}

func TestLiveOf(t *testing.T) {
	r := rotation.Record{ScrapeSeeds: 30}
	sn := plugin.Snapshot{Size: 100, Downloaded: 10, Seeders: 2, SwarmSeeders: 5, State: domain.StateStalled, QueuePos: 4, Speed: 9}
	l := liveOf(sn, r)
	if l.Size != 100 || l.Downloaded != 10 || l.Seeders != 2 || l.Swarm != 30 || !l.Running || l.QueuePos != 4 || l.Speed != 9 {
		t.Fatalf("%+v", l)
	}
	sn.NoMetadata, sn.State, sn.Seeders = true, domain.StateQueued, -1
	if l := liveOf(sn, rotation.Record{}); l.Size != 0 || l.Running || l.Seeders != 0 || l.Swarm != 5 {
		t.Fatalf("%+v", l)
	}
	if l := liveOf(plugin.Snapshot{State: domain.StateDownloading}, r); !l.Running {
		t.Fatal("downloading runs")
	}
}

func TestScrapeStoresCounts(t *testing.T) {
	e := newEnv()
	deadTop(e)
	priv := snap("p", 5, domain.StateQueued, mib, 0, 0)
	priv.Private = true
	short := snap("s", 6, domain.StateQueued, mib, 0, 0)
	short.InfoHashV1 = "abc"
	e.list = append(e.list, dl(5, "p"), dl(6, "s"), dl(7, "x"))
	e.client.snaps = append(e.client.snaps, priv, short, snap("x", 7, domain.StateQueued, mib, 0, 0))
	e.client.announces = map[string][]string{"a": {"udp://t/announce"}, "b": {"udp://t/announce", "http://h/announce"},
		"c": {"http://h/announce"}, "d": {}, "p": {"udp://t/announce"}, "s": {"udp://t/announce"}}
	e.sc.counts = map[string]scrape.Count{hash40("a"): {Seeders: 3, Leechers: 4}}
	if err := e.svc.Scrape(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := e.sc.asked; len(got["udp://t/announce"]) != 2 || len(got["http://h/announce"]) != 2 || len(got) != 2 {
		t.Fatalf("%v", got)
	}
	if !strings.Contains(e.logs.String(), "rotation: scraped\" torrents=3 trackers=2 answered=1") {
		t.Fatalf("summary: %s", e.logs.String())
	}
	if r := e.st.recs[1]; r.ScrapeSeeds != 3 || r.ScrapePeers != 4 || r.ScrapedAt != t0 || r.Phase != rotation.Waiting {
		t.Fatalf("%+v", r)
	}
	if r, ok := e.st.recs[2]; !ok || r.ScrapeSeeds != 0 || r.ScrapedAt != t0 {
		t.Fatalf("no answer counts 0: %+v", r)
	}
	for _, id := range []int64{4, 5, 6, 7} {
		if _, ok := e.st.recs[id]; ok {
			t.Errorf("%d: not scraped", id)
		}
	}
	calls := e.client.annCalls
	_ = e.svc.Scrape(t.Context())
	if e.client.annCalls != calls {
		t.Fatal("announce addresses are remembered")
	}
}

func TestScrapeWithoutAnnounceCapabilityOrOnErrors(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.announce = false
	if err := e.svc.Scrape(t.Context()); err != nil || len(e.sc.asked) != 0 {
		t.Fatalf("%v %v", err, e.sc.asked)
	}
	e.announce, e.client.annErr = true, errBoom
	e.client.announces = map[string][]string{"a": {"udp://t/announce"}}
	if err := e.svc.Scrape(t.Context()); err != nil || len(e.sc.asked) != 0 {
		t.Fatalf("%v %v", err, e.sc.asked)
	}
	e.listErr = errBoom
	if err := e.svc.Scrape(t.Context()); err == nil {
		t.Fatal("downloads unreadable")
	}
	e.listErr, e.st.allErr = nil, errBoom
	if err := e.svc.Scrape(t.Context()); err == nil {
		t.Fatal("records unreadable")
	}
}

func deadRecord(id int64) rotation.Record {
	return rotation.Record{DownloadID: id, Phase: rotation.Waiting, Trials: 4, FirstSeen: t0.Add(-72 * time.Hour),
		ScrapedAt: t0.Add(-time.Hour)}
}

func TestDeadReleaseRule(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.st.recs[1], e.st.recs[3] = deadRecord(1), rotation.Record{DownloadID: 3, Phase: rotation.Waiting}
	rule := e.svc.DeadReleaseRule()
	if rule.ID != RuleDeadRelease || rule.Mode != rules.ModeDryRun || rule.Cap != 5 {
		t.Fatalf("%+v", rule)
	}
	cands, err := rule.Find(t.Context())
	if err != nil || len(cands) != 1 || cands[0].Key != "1" || cands[0].Evidence["trials"] != 4 {
		t.Fatalf("%v %+v", err, cands)
	}
	if ok, err := rule.Recheck(t.Context(), cands[0]); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if _, err := rule.Act(t.Context(), cands[0]); err != nil || !slices.Equal(e.removed, []int64{1}) {
		t.Fatalf("%v %v", err, e.removed)
	}
}

func TestDeadReleaseOffersPeerFirst(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.withFallback()
	e.st.recs[1] = deadRecord(1)
	rule := e.svc.DeadReleaseRule()
	e.fb.took = true
	if _, err := rule.Act(t.Context(), rules.Candidate{Key: "1"}); err != nil || len(e.removed) != 0 || !slices.Equal(e.fb.offered, []int64{1}) {
		t.Fatalf("%v %v %v", err, e.removed, e.fb.offered)
	}
	e.fb.took = false
	if _, _ = rule.Act(t.Context(), rules.Candidate{Key: "1"}); !slices.Equal(e.removed, []int64{1}) {
		t.Fatalf("%v", e.removed)
	}
	e.fb.replacing = true
	if cands, _ := rule.Find(t.Context()); len(cands) != 0 {
		t.Fatal("a peer transfer already stands in")
	}
}

func TestDeadReleaseRecheckMisses(t *testing.T) {
	e := newEnv()
	deadTop(e)
	rule := e.svc.DeadReleaseRule()
	if ok, err := rule.Recheck(t.Context(), rules.Candidate{Key: "x"}); err == nil || ok {
		t.Fatal("bad key")
	}
	e.st.recs[2] = deadRecord(2)
	if ok, _ := rule.Recheck(t.Context(), rules.Candidate{Key: "1"}); ok {
		t.Fatal("another download's record does not count")
	}
	delete(e.st.recs, 2)
	e.st.recs[1] = deadRecord(1)
	if ok, _ := rule.Recheck(t.Context(), rules.Candidate{Key: "2"}); ok {
		t.Fatal("a download without a record is not dead")
	}
	delete(e.st.recs, 1)
	if ok, err := rule.Recheck(t.Context(), rules.Candidate{Key: "1"}); ok || err != nil {
		t.Fatal("no record")
	}
	e.st.recs[1] = deadRecord(1)
	e.list[0].Seeders = 2
	if ok, _ := rule.Recheck(t.Context(), rules.Candidate{Key: "1"}); ok {
		t.Fatal("seeders connected since")
	}
	if _, err := rule.Act(t.Context(), rules.Candidate{Key: "1"}); err != nil || len(e.removed) != 0 {
		t.Fatal("act re-checks")
	}
	e.listErr = errBoom
	if _, err := rule.Find(t.Context()); err == nil {
		t.Fatal("downloads unreadable")
	}
	if ok, err := rule.Recheck(t.Context(), rules.Candidate{Key: "1"}); err == nil || ok {
		t.Fatal("downloads unreadable")
	}
	e.listErr, e.st.allErr = nil, errBoom
	if _, err := rule.Find(t.Context()); err == nil {
		t.Fatal("records unreadable")
	}
}

func TestNewDefaults(t *testing.T) {
	s := New(Deps{})
	if s.d.Now == nil || s.d.Log == nil || s.d.Fallback() != nil {
		t.Fatal("defaults")
	}
	if got := s.d.Now(); time.Since(got) > time.Minute {
		t.Fatal("clock")
	}
}

func TestDeadReleaseDescribesItsLimits(t *testing.T) {
	e := newEnv()
	deadTop(e)
	e.st.recs[1] = deadRecord(1)
	rule := e.svc.DeadReleaseRule()
	if rule.Subject != "download" || rule.Trigger != "" ||
		rule.Description != "Gives up a torrent proven to have no seeders: removes it, blocklists the release and searches again" {
		t.Fatalf("%+v", rule)
	}
	cands, err := rule.Find(t.Context())
	if err != nil || len(cands) != 1 {
		t.Fatal(cands, err)
	}
	ev := cands[0].Evidence
	limits := ev["limits"].(map[string]any)
	if limits["trials"] != rotation.DeadTrials || limits["hoursWithoutProgress"] != 48 || limits["scrapeSeeds"] != 0 ||
		ev["hoursWithoutProgress"] != 72 {
		t.Fatalf("%+v", ev)
	}
	rec := deadRecord(1)
	rec.ProgressAt = t0.Add(-50 * time.Hour)
	e.st.recs[1] = rec
	if cands, _ := rule.Find(t.Context()); len(cands) != 1 || cands[0].Evidence["hoursWithoutProgress"] != 50 {
		t.Fatalf("since the last progress: %+v", cands)
	}
}

func (e *env) takeAway(gone *bool) {
	e.svc.d.Storage = testkit.TakeAway(gone, "/music", domain.KindMusic)
}

func TestDownloadsWhoseStorageIsAwayAreLeftAlone(t *testing.T) {
	e := newEnv()
	deadTop(e)
	gone := true
	e.takeAway(&gone)
	e.st.recs[1] = deadRecord(1)
	if err := errors.Join(e.svc.Tick(t.Context()), e.svc.Scrape(t.Context())); err != nil {
		t.Fatal(err)
	}
	if cands, err := e.svc.DeadReleaseRule().Find(t.Context()); err != nil || len(cands) != 0 {
		t.Fatalf("%v %v", err, cands)
	}
	res, err := e.svc.Downplay(t.Context(), DownplayRequest{})
	if err != nil || len(res.Clients) != 0 || len(e.client.moves) != 0 || len(e.sc.asked) != 0 {
		t.Fatalf("%v %+v %v %v", err, res, e.client.moves, e.sc.asked)
	}
	if seen, _ := e.svc.Look(t.Context(), []int64{1}); len(seen) != 0 {
		t.Fatalf("%+v", seen)
	}
	if e.st.recs[1].Trials != 4 {
		t.Fatal("the records stay")
	}
}

func TestTheTimeWithoutStorageCountsForNothing(t *testing.T) {
	e := newEnv()
	deadTop(e)
	_ = e.svc.Tick(t.Context())
	e.client.snaps[2].State = domain.StateDownloading
	e.now = e.now.Add(3 * 24 * time.Hour)
	back := e.now.Add(-time.Minute)
	e.svc.d.ReturnedAt = func(k domain.MediaKind, _ ...string) time.Time {
		if k != domain.KindMusic {
			t.Errorf("asked about %s", k)
		}
		return back
	}
	if err := e.svc.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if r := e.st.recs[3]; r.Phase != rotation.Probe || r.Trials != 0 || !r.TrialStart.Equal(e.now) {
		t.Fatalf("the trial runs again: %+v", r)
	}
	dead := deadRecord(1)
	dead.ScrapedAt = e.now
	e.st.recs[1] = dead
	rule := e.svc.DeadReleaseRule()
	if c, _ := rule.Find(t.Context()); len(c) != 0 {
		t.Fatalf("%+v", c)
	}
	back = e.now.Add(-rotation.DeadAfter)
	if c, _ := rule.Find(t.Context()); len(c) != 1 {
		t.Fatalf("%+v", c)
	}
}
