// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotation

import (
	"slices"
	"testing"
	"time"
)

const kib = 1024

// active is a download the client runs at speed (B/s) at queue position pos.
func active(id int64, pos int, speed int64) Candidate {
	c := cand(id, 100*mib, 10)
	c.QueuePos, c.Speed, c.Downloaded = pos, speed, 10*mib
	return c
}

// queued is a download waiting in the client queue at pos.
func queued(id int64, pos int) Candidate {
	c := active(id, pos, 0)
	c.Running = false
	return c
}

func recOf(p DownplayPlan, id int64) (Record, bool) {
	for _, r := range p.Records {
		if r.DownloadID == id {
			return r, true
		}
	}
	return Record{}, false
}

func TestDownplayMovesStalledDownAndNextInLineUp(t *testing.T) {
	cands := []Candidate{
		active(1, 1, 900*kib), active(2, 2, 0), active(3, 3, 499*kib), active(4, 4, 500*kib),
		queued(10, 12), queued(11, 5), queued(12, 7), queued(13, 6),
	}
	p := Downplay(now, 500*kib, cands)
	if want := []int64{2, 3}; !slices.Equal(p.Down, want) {
		t.Fatalf("down %v, want %v", p.Down, want)
	}
	// next in line by client queue position, the first in line first
	if want := []int64{11, 13}; !slices.Equal(p.Up, want) {
		t.Fatalf("up %v, want %v", p.Up, want)
	}
	if len(p.Records) != 4 {
		t.Fatalf("only touched records: %+v", p.Records)
	}
}

func TestDownplayRecords(t *testing.T) {
	down := active(2, 2, 0)
	down.Trials, down.Swarm = 2, 7
	up := queued(11, 5)
	up.WaitUntil, up.DownplayedAt, up.Swarm = ago(time.Minute), ago(time.Hour), 3
	p := Downplay(now, 500*kib, []Candidate{down, up})
	r, _ := recOf(p, 2)
	if r.Phase != Waiting || r.Trials != 3 || !r.WaitUntil.Equal(now.Add(4*time.Hour)) || r.SeedsAtTrial != 7 ||
		!r.DownplayedAt.Equal(now) {
		t.Fatalf("downplayed record %+v", r)
	}
	u, _ := recOf(p, 11)
	if u.Phase != Main || !u.TrialStart.Equal(now) || u.TrialBytes != 10*mib || !u.WaitUntil.IsZero() ||
		!u.DownplayedAt.IsZero() || u.SeedsAtTrial != 3 {
		t.Fatalf("promoted record %+v", u)
	}
}

func TestDownplayPromotesAtMostWhatItDownplayed(t *testing.T) {
	p := Downplay(now, 500*kib, []Candidate{active(1, 2, 0), queued(2, 3), queued(3, 1)})
	if !slices.Equal(p.Up, []int64{3}) {
		t.Fatalf("%v", p.Up)
	}
	p = Downplay(now, 500*kib, []Candidate{active(1, 1, 0), active(2, 2, 0), queued(3, 4)})
	if !slices.Equal(p.Down, []int64{1, 2}) || !slices.Equal(p.Up, []int64{3}) {
		t.Fatalf("fewer waiting: %v %v", p.Down, p.Up)
	}
	p = Downplay(now, 500*kib, []Candidate{active(1, 1, 600*kib), queued(3, 4)})
	if len(p.Down) != 0 || len(p.Up) != 0 || len(p.Records) != 0 {
		t.Fatalf("nothing stalled: %+v", p)
	}
}

func TestDownplayGivesTrialsTheirTimeAndKeepsWaitsWaiting(t *testing.T) {
	young := active(1, 1, 0)
	young.Phase, young.TrialStart = Main, ago(Trial-time.Second)
	probing := active(2, 2, 0)
	probing.Phase, probing.TrialStart = Probe, ago(time.Minute)
	old := active(3, 3, 0)
	old.Phase, old.TrialStart = Main, ago(Trial)
	waitingOld := active(4, 4, 0) // a waiting record's phase clock does not protect it
	waitingOld.TrialStart = ago(time.Minute)
	inWait := queued(5, 5)
	inWait.WaitUntil = now.Add(time.Second)
	waitOver := queued(6, 6)
	waitOver.WaitUntil = now
	unqueued := queued(7, 0)
	p := Downplay(now, 500*kib, []Candidate{young, probing, old, waitingOld, inWait, waitOver, unqueued})
	if !slices.Equal(p.Down, []int64{3, 4}) {
		t.Fatalf("down %v", p.Down)
	}
	if !slices.Equal(p.Up, []int64{6}) {
		t.Fatalf("up %v", p.Up)
	}
}

func TestPhaseChangeClearsTheDownplayMark(t *testing.T) {
	c := cand(1, 100*mib, 50)
	c.DownplayedAt = ago(2 * time.Hour)
	r := Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{c})
	if rec := record(r, 1); rec.Phase != Probe || !rec.DownplayedAt.IsZero() {
		t.Fatalf("%+v", rec)
	}
	kept := cand(2, 100*mib, 50)
	kept.DownplayedAt, kept.WaitUntil, kept.SeedsAtTrial = ago(time.Hour), now.Add(time.Hour), 50
	r = Plan(now, Config{Band: 2, ProbeShare: 0.5}, []Candidate{kept})
	if rec := record(r, 2); !rec.DownplayedAt.Equal(ago(time.Hour)) {
		t.Fatalf("no change keeps the mark: %+v", rec)
	}
}
