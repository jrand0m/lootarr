// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotation

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// pin marks a candidate pinned at the given time.
func pin(c Candidate, at time.Duration) Candidate {
	c.Pinned = ago(at)
	return c
}

func TestPinnedWaitingBecomesMainAndLeadsTheOrder(t *testing.T) {
	cands := []Candidate{main_(1, 50*kib, time.Hour), main_(2, 80*kib, time.Hour), pin(cand(3, 900*mib, 0), time.Minute)}
	r := Plan(now, Config{Band: 3, ProbeShare: 0.34}, cands)
	if phases(r)[3] != Main {
		t.Fatalf("pinned is main: %+v", r.Records)
	}
	if r.Order[0] != 3 {
		t.Fatalf("pinned first in the order: %v", r.Order)
	}
	if ch := changeOf(r, 3); ch.Reason != ReasonPinned || ch.From != Waiting {
		t.Fatalf("change %+v", ch)
	}
}

func TestLatestPinFirst(t *testing.T) {
	cands := []Candidate{pin(cand(1, mib, 5), time.Hour), pin(cand(2, 900*mib, 0), time.Minute), pin(cand(3, mib, 5), 2*time.Hour)}
	r := Plan(now, Config{Band: 10}, cands)
	if want := []int64{2, 1, 3}; !slices.Equal(r.Order[:3], want) {
		t.Fatalf("order %v, want %v first", r.Order, want)
	}
}

func TestPinnedIsNeverJudgedDemotedParkedOrSentAway(t *testing.T) {
	slowProbe := pin(probe(1, 30*time.Minute, 0, 0), time.Hour)
	slowMain := pin(main_(2, 10, time.Hour), time.Hour)
	waiting := pin(cand(3, mib, 0), time.Hour)
	waiting.WaitUntil, waiting.Trials = now.Add(time.Hour), 2
	fast := main_(4, 900*kib, time.Hour)
	r := Plan(now, Config{Band: 1, ProbeShare: 0.1}, []Candidate{slowProbe, slowMain, waiting, fast})
	for _, id := range []int64{1, 2, 3} {
		if phases(r)[id] != Main {
			t.Fatalf("%d is %s, want main: %+v", id, phases(r)[id], r.Changes)
		}
		if slices.Contains(r.Bottom, id) {
			t.Fatalf("%d sent to the bottom", id)
		}
	}
	if rec := record(r, 3); !rec.WaitUntil.IsZero() {
		t.Fatalf("a pinned download waits for nothing: %+v", rec)
	}
	if phases(r)[4] != Waiting {
		t.Fatalf("the pinned take the band: %+v", r.Records)
	}
}

func TestPinnedCountsAsAMainSlot(t *testing.T) {
	cands := []Candidate{pin(cand(1, mib, 0), time.Minute), main_(2, 900*kib, time.Hour), main_(3, 800*kib, time.Hour), cand(4, mib, 9)}
	r := Plan(now, Config{Band: 3, ProbeShare: 0.34}, cands) // 2 main, 1 probe
	if got := phases(r); got[1] != Main || got[4] != Probe || (got[2] == Main) == (got[3] == Main) {
		t.Fatalf("one main left for the proven, the probe kept: %v", got)
	}
}

func TestPinnedKeepsTheTopOverSixtyTicks(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 9))
	var cands []Candidate
	for id := int64(1); id <= 30; id++ {
		cands = append(cands, cand(id, int64(1+rng.IntN(900))*mib, rng.IntN(40)))
	}
	cands[17] = pin(cands[17], time.Minute)
	at := now
	for tick := 0; tick < 60; tick++ {
		for i := range cands {
			cands[i].Running = rng.IntN(4) != 0
			cands[i].Downloaded += int64(rng.IntN(3)) * mib
			cands[i].Rate, cands[i].Measured = float64(rng.IntN(5000)), rng.IntN(2) == 0
		}
		r := Plan(at, Config{Band: 10, ProbeShare: 0.1}, cands)
		if r.Order[0] != 18 || slices.Contains(r.Bottom, 18) {
			t.Fatalf("tick %d: pinned left the top: %v bottom %v", tick, r.Order, r.Bottom)
		}
		for i, rec := range r.Records {
			cands[i].Record = rec
		}
		at = at.Add(time.Minute)
	}
}

func TestDownplayNeverPicksPinned(t *testing.T) {
	stalled := active(1, 1, 0)
	stalled.Pinned = ago(time.Minute)
	p := Downplay(now, 500*kib, []Candidate{stalled, active(2, 2, 0), queued(3, 3), queued(4, 4)})
	if !slices.Equal(p.Down, []int64{2}) || !slices.Equal(p.Up, []int64{3}) {
		t.Fatalf("down %v up %v", p.Down, p.Up)
	}
}

func changeOf(r Result, id int64) Change {
	for _, c := range r.Changes {
		if c.DownloadID == id {
			return c
		}
	}
	return Change{}
}

func TestUnpinnedIsAMainWithAFreshClock(t *testing.T) {
	c := pin(main_(1, 10, 3*time.Hour), time.Hour)
	c.Downloaded = 7 * mib
	r := Plan(now, Config{Band: 10}, []Candidate{c})
	rec := record(r, 1)
	if !rec.TrialStart.Equal(now) || rec.TrialBytes != 7*mib || len(r.Changes) != 0 {
		t.Fatalf("clock restarts while pinned: %+v %+v", rec, r.Changes)
	}
	later := Candidate{Record: rec, Live: c.Live}
	if r := Plan(now.Add(time.Minute), Config{Band: 10}, []Candidate{later}); phases(r)[1] != Main {
		t.Fatalf("unpinned slow main keeps its grace: %+v", r.Changes)
	}
}
