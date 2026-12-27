// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotation

import (
	"math/rand/v2"
	"testing"
	"time"
)

var now = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

const mib = 1 << 20

func ago(d time.Duration) time.Time { return now.Add(-d) }

// cand is a waiting, never-tried torrent with size and swarm seeders.
func cand(id int64, size int64, swarm int) Candidate {
	return Candidate{Record: Record{DownloadID: id, Phase: Waiting, FirstSeen: ago(time.Hour)},
		Live: Live{Size: size, Swarm: swarm, Running: true}}
}

func main_(id int64, rate float64, since time.Duration) Candidate {
	c := cand(id, 100*mib, 10)
	c.Phase, c.Rate, c.Measured, c.TrialStart = Main, rate, true, ago(since)
	return c
}

func probe(id int64, started time.Duration, startBytes, nowBytes int64) Candidate {
	c := cand(id, 100*mib, 10)
	c.Phase, c.TrialStart, c.TrialBytes, c.Downloaded = Probe, ago(started), startBytes, nowBytes
	return c
}

func phases(r Result) map[int64]Phase {
	out := map[int64]Phase{}
	for _, rec := range r.Records {
		out[rec.DownloadID] = rec.Phase
	}
	return out
}

func record(r Result, id int64) Record {
	for _, rec := range r.Records {
		if rec.DownloadID == id {
			return rec
		}
	}
	return Record{}
}

func TestSlots(t *testing.T) {
	for _, tc := range []struct {
		c           Config
		main, probe int
	}{
		{Config{Band: 10, ProbeShare: 0.1}, 9, 1},
		{Config{Band: 10, ProbeShare: 0.25}, 7, 3},
		{Config{Band: 10, ProbeShare: 0}, 9, 1},
		{Config{Band: 1, ProbeShare: 0.1}, 0, 1},
		{Config{Band: 0, ProbeShare: 0.1}, 9, 1},
		{Config{Band: 20, ProbeShare: 0.04}, 19, 1},
	} {
		m, p := tc.c.Slots()
		if m != tc.main || p != tc.probe {
			t.Errorf("%+v: got %d/%d, want %d/%d", tc.c, m, p, tc.main, tc.probe)
		}
	}
}

func TestExpectedRate(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    Candidate
		want float64
	}{
		{"measured", Candidate{Record: Record{Measured: true, Rate: 5000}}, 5000},
		{"measured zero floors at 1", Candidate{Record: Record{Measured: true}}, 1},
		{"no seeders", Candidate{}, 1024},
		{"seeders", Candidate{Live: Live{Swarm: 4}}, 4 * 25 * 1024},
		{"capped", Candidate{Live: Live{Swarm: 1000}}, 5 * mib},
	} {
		if got := ExpectedRate(tc.c); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLeft(t *testing.T) {
	if got := Left(Live{}); got != 1<<30 {
		t.Errorf("no metadata: %d", got)
	}
	if got := Left(Live{Size: 100, Downloaded: 40}); got != 60 {
		t.Errorf("partial: %d", got)
	}
	if got := Left(Live{Size: 100, Downloaded: 140}); got != 0 {
		t.Errorf("over: %d", got)
	}
}

func TestETAOrdersShorterFirst(t *testing.T) {
	small, big := cand(1, 10*mib, 10), cand(2, 1000*mib, 10)
	if !(ETA(small) < ETA(big)) {
		t.Fatal("smaller remaining should finish first")
	}
	many := cand(3, 1000*mib, 200)
	if !(ETA(many) < ETA(big)) {
		t.Fatal("more seeders should finish first")
	}
}

func TestWaitFor(t *testing.T) {
	want := []time.Duration{time.Hour, time.Hour, 2 * time.Hour, 4 * time.Hour, 8 * time.Hour, 16 * time.Hour, 24 * time.Hour, 24 * time.Hour}
	for trials, w := range want {
		if got := WaitFor(trials); got != w {
			t.Errorf("trials %d: %v, want %v", trials, got, w)
		}
	}
}

func TestObserve(t *testing.T) {
	r := Record{LastBytes: 1000, LastSeen: ago(time.Minute)}
	got := Observe(r, Live{Downloaded: 1000 + 60*1000, Running: true}, now)
	if got.Rate != 1000 || !got.Measured || got.ProgressAt != now || got.LastBytes != 61000 || got.LastSeen != now {
		t.Fatalf("first measure: %+v", got)
	}
	again := Observe(got, Live{Downloaded: 61000, Running: true}, now.Add(time.Minute))
	if again.Rate != 700 || again.ProgressAt != now {
		t.Fatalf("average and progress: %+v", again)
	}
	queued := Observe(got, Live{Downloaded: 61000}, now.Add(time.Minute))
	if queued.Rate != 1000 || queued.LastSeen != now.Add(time.Minute) {
		t.Fatalf("a queued torrent keeps its rate: %+v", queued)
	}
	first := Observe(Record{}, Live{Downloaded: 500, Running: true}, now)
	if first.Measured || first.LastBytes != 500 || first.FirstSeen != now || !first.ProgressAt.IsZero() {
		t.Fatalf("first sight only remembers: %+v", first)
	}
	same := Observe(Record{LastBytes: 5, LastSeen: now}, Live{Downloaded: 9, Running: true}, now)
	if same.Measured {
		t.Fatalf("no time passed: %+v", same)
	}
	gap := Observe(Record{LastBytes: 5, LastSeen: ago(6 * time.Minute)}, Live{Downloaded: 9, Running: true}, now)
	if gap.Measured || gap.LastBytes != 9 {
		t.Fatalf("a long gap only re-anchors: %+v", gap)
	}
	edge := Observe(Record{LastBytes: 0, LastSeen: ago(5 * time.Minute)}, Live{Downloaded: 300, Running: true}, now)
	if !edge.Measured || edge.Rate != 1 {
		t.Fatalf("five minutes still measures: %+v", edge)
	}
	grew := Observe(Record{LastBytes: 5, LastSeen: ago(time.Minute)}, Live{Downloaded: 9}, now)
	if grew.ProgressAt != now || grew.Measured {
		t.Fatalf("queued but grew: %+v", grew)
	}
}

func TestProbePromotedWhenFast(t *testing.T) {
	c := probe(1, 11*time.Minute, 0, 11*60*4096)
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c})
	got := record(r, 1)
	if got.Phase != Main || !got.Measured || got.Rate != 4096 || got.ProgressAt != now {
		t.Fatalf("%+v", got)
	}
	if r.Changes[0].Reason != ReasonProven {
		t.Fatalf("%+v", r.Changes)
	}
}

func TestProbeDemotedWhenSlow(t *testing.T) {
	c := probe(1, 11*time.Minute, 0, 100)
	c.Swarm = 3
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c})
	got := record(r, 1)
	if got.Phase != Waiting || got.Trials != 1 || got.WaitUntil != now.Add(time.Hour) || got.SeedsAtTrial != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestProbeKeepsRunningDuringTrial(t *testing.T) {
	c := probe(1, 5*time.Minute, 0, 0)
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c})
	if phases(r)[1] != Probe || len(r.Changes) != 0 || r.Order[0] != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestMagnetTrialIsLonger(t *testing.T) {
	c := probe(1, 15*time.Minute, 0, 0)
	c.Size = 0
	if phases(Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c}))[1] != Probe {
		t.Fatal("a magnet gets 20 minutes")
	}
	c.TrialStart = ago(21 * time.Minute)
	if phases(Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c}))[1] != Waiting {
		t.Fatal("after 20 minutes without bytes it waits")
	}
}

func TestMainDemotedAfterGraceBelowFloor(t *testing.T) {
	slow := main_(1, 100, 16*time.Minute)
	young := main_(2, 100, 14*time.Minute)
	fast := main_(3, 1e6, time.Hour)
	idle := main_(4, 0, time.Hour)
	idle.Running = false
	r := Plan(now, Config{Band: 10, ProbeShare: 0.1}, []Candidate{slow, young, fast, idle})
	p := phases(r)
	if p[1] != Waiting || p[2] != Main || p[3] != Main || p[4] != Main {
		t.Fatalf("%v", p)
	}
	if got := record(r, 1); got.Trials != 1 || got.WaitUntil != now.Add(time.Hour) {
		t.Fatalf("%+v", got)
	}
	if len(r.Bottom) != 1 || r.Bottom[0] != 1 {
		t.Fatalf("a stalled main goes to the bottom: %v", r.Bottom)
	}
}

func TestIdleProbeTrialRestarts(t *testing.T) {
	c := probe(1, time.Hour, 0, 50)
	c.Running = false
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c})
	got := record(r, 1)
	if got.Phase != Probe || got.TrialStart != now || got.TrialBytes != 50 || len(r.Changes) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestPromotionStartsMainClock(t *testing.T) {
	c := probe(1, 11*time.Minute, 0, 11*60*4096)
	if got := record(Plan(now, Config{Band: 2}, []Candidate{c}), 1); got.TrialStart != now {
		t.Fatalf("%+v", got)
	}
	parked := cand(2, mib, 5)
	parked.Measured, parked.Rate, parked.TrialStart = true, 1e6, ago(time.Hour)
	if got := record(Plan(now, Config{Band: 2}, []Candidate{parked}), 2); got.Phase != Main || got.TrialStart != now {
		t.Fatalf("%+v", got)
	}
}

func TestSlowTrialGoesToBottom(t *testing.T) {
	r := Plan(now, Config{Band: 2}, []Candidate{probe(1, 11*time.Minute, 0, 0)})
	if len(r.Bottom) != 1 || r.Bottom[0] != 1 {
		t.Fatalf("%v", r.Bottom)
	}
}

func TestProbeFillsBestCandidateFirst(t *testing.T) {
	cands := []Candidate{cand(1, 4000*mib, 2), cand(2, 100*mib, 50), cand(3, 100*mib, 5)}
	r := Plan(now, Config{Band: 1, ProbeShare: 0.1}, cands)
	if p := phases(r); p[2] != Probe || p[1] != Waiting || p[3] != Waiting {
		t.Fatalf("%v", p)
	}
	got := record(r, 2)
	if got.TrialStart != now || got.SeedsAtTrial != 50 {
		t.Fatalf("%+v", got)
	}
	if len(r.Order) != 1 || r.Order[0] != 2 {
		t.Fatalf("%v", r.Order)
	}
}

func TestProbeTrialRemembersBytes(t *testing.T) {
	c := cand(1, 100*mib, 5)
	c.Downloaded = 77
	if got := record(Plan(now, Config{Band: 1}, []Candidate{c}), 1); got.TrialBytes != 77 {
		t.Fatalf("%+v", got)
	}
}

func TestFreeMainSlotsAreProbedToo(t *testing.T) {
	cands := []Candidate{cand(1, mib, 5), cand(2, mib, 5), cand(3, mib, 5)}
	r := Plan(now, Config{Band: 10, ProbeShare: 0.1}, cands)
	for id, ph := range phases(r) {
		if ph != Probe {
			t.Fatalf("%d: %s", id, ph)
		}
	}
	if len(r.Order) != 3 {
		t.Fatalf("%v", r.Order)
	}
}

func TestWaitingInWaitIsNotProbed(t *testing.T) {
	c := cand(1, mib, 5)
	c.Trials, c.WaitUntil, c.SeedsAtTrial = 1, now.Add(time.Minute), 5
	if phases(Plan(now, Config{Band: 2}, []Candidate{c}))[1] != Waiting {
		t.Fatal("still waiting")
	}
	c.Swarm = 6
	if phases(Plan(now, Config{Band: 2}, []Candidate{c}))[1] != Waiting {
		t.Fatal("one more seeder is noise")
	}
	c.Swarm = 7
	if phases(Plan(now, Config{Band: 2}, []Candidate{c}))[1] != Probe {
		t.Fatal("more seeders than at its last trial clears the wait")
	}
	c.Swarm, c.WaitUntil = 5, now
	if phases(Plan(now, Config{Band: 2}, []Candidate{c}))[1] != Probe {
		t.Fatal("wait over")
	}
}

func TestParkedProvenFastFillsMainBeforeProbes(t *testing.T) {
	parked := cand(1, 100*mib, 1)
	parked.Measured, parked.Rate = true, 1e6
	slow := cand(2, 100*mib, 1)
	slow.Measured, slow.Rate = true, 10
	fresh := cand(3, 100*mib, 1)
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{parked, slow, fresh})
	p := phases(r)
	if p[1] != Main || p[3] != Probe || p[2] != Waiting {
		t.Fatalf("%v", p)
	}
	if r.Order[0] != 1 || r.Order[1] != 3 {
		t.Fatalf("main first, then probes: %v", r.Order)
	}
}

func TestFullMainParksSlowestForProbe(t *testing.T) {
	a, b := main_(1, 1e6, 0), main_(2, 1e4, 0)
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{a, b, cand(3, mib, 5)})
	p := phases(r)
	if p[1] != Main || p[2] != Waiting || p[3] != Probe {
		t.Fatalf("%v", p)
	}
	if got := record(r, 2); got.Trials != 0 || !got.WaitUntil.IsZero() {
		t.Fatalf("parking carries no wait: %+v", got)
	}
}

func TestFullMainKeepsSlotsWhenNothingToProbe(t *testing.T) {
	a, b := main_(1, 1e6, 0), main_(2, 1e4, 0)
	waiting := cand(3, mib, 5)
	waiting.Trials, waiting.WaitUntil, waiting.SeedsAtTrial = 2, now.Add(time.Hour), 5
	p := phases(Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{a, b, waiting}))
	if p[1] != Main || p[2] != Main || p[3] != Waiting {
		t.Fatalf("exhausted queue: probe slots serve main: %v", p)
	}
}

func TestExhaustedQueueFillsWithParkedMain(t *testing.T) {
	a := main_(1, 1e6, 0)
	parked := cand(2, mib, 5)
	parked.Measured, parked.Rate = true, 5000
	parked2 := cand(3, mib, 5)
	parked2.Measured, parked2.Rate = true, 4000
	r := Plan(now, Config{Band: 3, ProbeShare: 0.34}, []Candidate{a, parked, parked2})
	if p := phases(r); p[2] != Main || p[3] != Main {
		t.Fatalf("%v", p)
	}
}

func TestOrderMainByETA(t *testing.T) {
	slow, fast := main_(1, 1e4, 0), main_(2, 1e6, 0)
	r := Plan(now, Config{Band: 5}, []Candidate{slow, fast})
	if r.Order[0] != 2 || r.Order[1] != 1 {
		t.Fatalf("%v", r.Order)
	}
}

func TestDead(t *testing.T) {
	base := cand(1, mib, 0)
	base.Trials, base.ProgressAt, base.ScrapedAt = 4, ago(49*time.Hour), ago(time.Hour)
	if !Dead(base, now) {
		t.Fatal("proven dead")
	}
	for name, mut := range map[string]func(*Candidate){
		"few trials":     func(c *Candidate) { c.Trials = 3 },
		"recent bytes":   func(c *Candidate) { c.ProgressAt = ago(47 * time.Hour) },
		"seeders":        func(c *Candidate) { c.ScrapeSeeds = 1 },
		"connected seed": func(c *Candidate) { c.Seeders = 1 },
		"old scrape":     func(c *Candidate) { c.ScrapedAt = ago(3 * time.Hour) },
		"never scraped":  func(c *Candidate) { c.ScrapedAt = time.Time{} },
		"in band":        func(c *Candidate) { c.Phase = Probe },
		"young":          func(c *Candidate) { c.ProgressAt, c.FirstSeen = time.Time{}, ago(time.Hour) },
	} {
		c := base
		mut(&c)
		if Dead(c, now) {
			t.Errorf("%s: not dead", name)
		}
	}
	never := base
	never.ProgressAt, never.FirstSeen = time.Time{}, ago(49*time.Hour)
	if !Dead(never, now) {
		t.Fatal("no progress since first seen 49 h ago")
	}
}

func TestBoundaries(t *testing.T) {
	cfg := Config{Band: 2, ProbeShare: 0.5}
	exact := probe(1, Trial, 10*mib, 10*mib+int64(Floor*Trial.Seconds()))
	if got := record(Plan(now, cfg, []Candidate{exact}), 1); got.Phase != Main || got.Rate != Floor {
		t.Fatalf("a trial of exactly 10 minutes at exactly the floor is proven: %+v", got)
	}
	slow := probe(1, Trial, 10*mib, 10*mib+100)
	if got := record(Plan(now, cfg, []Candidate{slow}), 1); got.Phase != Waiting {
		t.Fatalf("only the bytes of the trial count: %+v", got)
	}
	atFloor := main_(1, Floor, time.Hour)
	if phases(Plan(now, cfg, []Candidate{atFloor}))[1] != Main {
		t.Fatal("the floor itself is enough")
	}
	graceUp := main_(1, 10, MainGrace)
	if phases(Plan(now, cfg, []Candidate{graceUp}))[1] != Waiting {
		t.Fatal("demoted exactly when the grace ends")
	}
}

func TestProvenAtFloorIsNotProbed(t *testing.T) {
	c := cand(1, mib, 5)
	c.Measured, c.Rate = true, Floor
	r := Plan(now, Config{Band: 1}, []Candidate{c})
	if p := phases(r)[1]; p != Main {
		t.Fatalf("proven at the floor takes a main slot, not a trial: %s", p)
	}
}

func TestMeasuredSlowIsProbedAgainAfterItsWait(t *testing.T) {
	c := cand(1, mib, 5)
	c.Measured, c.Rate, c.Trials = true, 10, 2
	if p := phases(Plan(now, Config{Band: 1}, []Candidate{c}))[1]; p != Probe {
		t.Fatalf("%s", p)
	}
}

func TestZeroMainSlotsParkEveryMain(t *testing.T) {
	fast := main_(1, 1e6, 0)
	r := Plan(now, Config{Band: 1}, []Candidate{fast, cand(2, mib, 5)})
	if p := phases(r); p[1] != Waiting || p[2] != Probe {
		t.Fatalf("%v", p)
	}
}

func TestParkingCountsRunningProbes(t *testing.T) {
	running := probe(1, time.Minute, 0, 0)
	cands := []Candidate{running, main_(2, 1e6, 0), main_(3, 5e5, 0), main_(4, 1e4, 0), cand(5, mib, 5)}
	p := phases(Plan(now, Config{Band: 4, ProbeShare: 0.5}, cands))
	if p[1] != Probe || p[2] != Main || p[3] != Main || p[4] != Waiting || p[5] != Probe {
		t.Fatalf("%v", p)
	}
}

func TestProbeFillCountsRunningProbes(t *testing.T) {
	running := probe(1, time.Minute, 0, 0)
	cands := []Candidate{running, main_(2, 1e6, 0), cand(3, mib, 9), cand(4, mib, 5)}
	p := phases(Plan(now, Config{Band: 3, ProbeShare: 0.34}, cands))
	if p[3] != Probe || p[4] != Waiting {
		t.Fatalf("one free slot, one new trial: %v", p)
	}
}

func TestObserveSmoothsAndMeasuresShortGaps(t *testing.T) {
	r := Record{Rate: 1000, Measured: true, LastBytes: 0, LastSeen: ago(time.Minute)}
	if got := Observe(r, Live{Downloaded: 60 * 3000, Running: true}, now); got.Rate != 0.7*1000+0.3*3000 {
		t.Fatalf("%v", got.Rate)
	}
	half := Observe(Record{LastSeen: now.Add(-500 * time.Millisecond)}, Live{Downloaded: 100, Running: true}, now)
	if !half.Measured || half.Rate != 200 {
		t.Fatalf("half a second still measures: %+v", half)
	}
}

func TestOneSeederGuess(t *testing.T) {
	if got := ExpectedRate(Candidate{Live: Live{Swarm: 1}}); got != 25*1024 {
		t.Fatalf("%v", got)
	}
}

func TestDeadAtItsLimits(t *testing.T) {
	c := cand(1, mib, 0)
	c.Trials, c.ProgressAt, c.ScrapedAt = 4, ago(DeadAfter), ago(ScrapeFresh)
	if !Dead(c, now) {
		t.Fatal("exactly 48 h without progress and a scrape exactly 2 h old")
	}
}

func TestProbeRoomCountsOnlyWaiting(t *testing.T) {
	// a running trial is not a candidate for more room
	running := probe(1, time.Minute, 0, 0)
	cands := []Candidate{running, main_(2, 1e6, 0), main_(3, 9e5, 0), main_(4, 8e5, 0), main_(5, 7e5, 0), cand(6, mib, 5)}
	r := Plan(now, Config{Band: 6, ProbeShare: 0.5}, cands)
	if len(r.Changes) != 1 || r.Changes[0].DownloadID != 6 {
		t.Fatalf("only the new trial: %+v", r.Changes)
	}
	p := phases(r)
	for id := int64(2); id <= 5; id++ {
		if p[id] != Main {
			t.Fatalf("%d parked: %v", id, p)
		}
	}
	if p[6] != Probe {
		t.Fatalf("%v", p)
	}
}

func TestProbeRoomIsQuotaMinusRunning(t *testing.T) {
	running := probe(1, time.Minute, 0, 0)
	cands := []Candidate{running, main_(2, 1e6, 0), main_(3, 9e5, 0), main_(4, 8e5, 0), cand(5, mib, 5), cand(6, mib, 5), cand(7, mib, 5)}
	r := Plan(now, Config{Band: 4, ProbeShare: 0.5}, cands)
	p := phases(r)
	if p[2] != Main || p[3] != Main || p[4] != Waiting {
		t.Fatalf("one probe slot is free: park one main only: %v", p)
	}
	if len(r.Changes) != 2 || r.Changes[0].DownloadID != 4 || r.Changes[0].Reason != ReasonParked || r.Changes[1].DownloadID != 5 {
		t.Fatalf("park one, try one, nothing else: %+v", r.Changes)
	}
}

func TestFullProbeSlotsParkNothing(t *testing.T) {
	running := probe(1, time.Minute, 0, 0)
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{running, main_(2, 1e6, 0), cand(3, mib, 5)})
	if p := phases(r); p[2] != Main || p[3] != Waiting || len(r.Changes) != 0 {
		t.Fatalf("%v %+v", p, r.Changes)
	}
}

func TestExtraTrialsDoNotChurnMains(t *testing.T) {
	cands := []Candidate{probe(1, time.Minute, 0, 0), probe(2, time.Minute, 0, 0)}
	for id := int64(3); id <= 11; id++ {
		cands = append(cands, main_(id, 1e5*float64(id), time.Hour))
	}
	cands = append(cands, cand(12, mib, 5))
	r := Plan(now, Config{Band: 10, ProbeShare: 0.1}, cands)
	if len(r.Changes) != 0 {
		t.Fatalf("an over-full band settles without parking a main: %+v", r.Changes)
	}
}

// TestNoRoundTrips runs the planner over generated bands and checks it never
// moves a download away and back within one tick (churn).
func TestNoRoundTrips(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	phases := []Phase{Waiting, Probe, Main}
	for round := 0; round < 3000; round++ {
		var cands []Candidate
		for id := int64(1); id <= int64(1+rng.IntN(20)); id++ {
			c := cand(id, int64(1+rng.IntN(1000))*mib, rng.IntN(50))
			c.Phase = phases[rng.IntN(3)]
			c.Measured, c.Rate = rng.IntN(2) == 0, float64(rng.IntN(8000))
			c.TrialStart = ago(time.Duration(rng.IntN(30)) * time.Minute)
			c.Downloaded = int64(rng.IntN(5)) * mib
			c.Running = rng.IntN(5) != 0
			if rng.IntN(3) == 0 {
				c.Trials, c.WaitUntil, c.SeedsAtTrial = 1+rng.IntN(5), now.Add(time.Duration(rng.IntN(120)-60)*time.Minute), rng.IntN(50)
			}
			cands = append(cands, c)
		}
		cfg := Config{Band: 1 + rng.IntN(12), ProbeShare: float64(rng.IntN(6)) / 10}
		first := map[int64]Phase{}
		r := Plan(now, cfg, cands)
		for _, ch := range r.Changes {
			if from, ok := first[ch.DownloadID]; ok && from == ch.To {
				t.Fatalf("round %d: %d went back to %s (%+v): %+v", round, ch.DownloadID, ch.To, cfg, r.Changes)
			}
			if _, ok := first[ch.DownloadID]; !ok {
				first[ch.DownloadID] = ch.From
			}
		}
	}
}

func TestATrialTheStorageInterruptedStartsAgain(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := Record{Phase: Probe, TrialStart: t0, TrialBytes: 5}
	l := Live{Downloaded: 9}
	if got := Restart(r, l, t0, t0.Add(time.Hour)); got != r {
		t.Fatalf("%+v", got)
	}
	got := Restart(r, l, t0.Add(time.Minute), t0.Add(time.Hour))
	if got.TrialStart != t0.Add(time.Hour) || got.TrialBytes != 9 {
		t.Fatalf("%+v", got)
	}
}
