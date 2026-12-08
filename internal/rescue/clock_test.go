// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/rotation"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

const mib = 1 << 20

// run feeds one reading per minute for n minutes: the client runs it with
// seeders connected and grows by perMin bytes a minute.
func run(c Clock, from time.Time, n int, l Look, perMin int64) (Clock, Verdict, time.Time) {
	var v Verdict
	at := from
	for i := 0; i < n; i++ {
		at = at.Add(time.Minute)
		l.Live.Downloaded += perMin
		c, v = Tick(c, l, at)
		if v != Quiet {
			return c, v, at
		}
	}
	return c, v, at
}

func running(seeders int) Look {
	return Look{Found: true, Live: rotation.Live{Size: 100 * mib, Running: true, Seeders: seeders}}
}

func TestStarvedByNoSeedersAfterTenMinutes(t *testing.T) {
	c, _ := Tick(Clock{}, running(0), t0)
	c, v, at := run(c, t0, 30, running(0), 0)
	if v != Starved || at.Sub(t0) != 10*time.Minute {
		t.Fatalf("starved after %v: %v", at.Sub(t0), v)
	}
	if c.NoSeeds != 10*time.Minute {
		t.Fatalf("no seeders for %v", c.NoSeeds)
	}
}

func TestASuccessfulScrapeWithSeedersHoldsTheZeroSeederPathBack(t *testing.T) {
	c, _ := Tick(Clock{}, running(0), t0)
	c.Scrape = Scrape{OK: true, Seeders: 4, At: t0}
	_, v, at := run(c, t0, 15, running(0), 5*mib) // fast enough: not too slow either
	if v != Quiet {
		t.Fatalf("starved at %v despite a fresh scrape with seeders", at.Sub(t0))
	}
}

func TestAStaleOrFailedScrapeLeavesTheClientCountToDecide(t *testing.T) {
	for name, sc := range map[string]Scrape{
		"failed": {OK: false, Seeders: 4, At: t0},
		"stale":  {OK: true, Seeders: 4, At: t0.Add(-31 * time.Minute)},
		"zero":   {OK: true, Seeders: 0, At: t0},
		"never":  {},
	} {
		c, _ := Tick(Clock{}, running(0), t0)
		c.Scrape = sc
		_, v, at := run(c, t0, 15, running(0), 5*mib)
		if v != Starved || at.Sub(t0) != 10*time.Minute {
			t.Errorf("%s: %v at %v", name, v, at.Sub(t0))
		}
	}
	c, _ := Tick(Clock{}, running(0), t0)
	c.Scrape = Scrape{OK: true, Seeders: 4, At: t0.Add(-20 * time.Minute)} // 30 min old at the 10th minute
	if _, v, _ := run(c, t0, 10, running(0), 5*mib); v != Quiet {
		t.Errorf("a 30-minute-old scrape still counts")
	}
}

func TestSeedersResetTheZeroSeederCount(t *testing.T) {
	c, _ := Tick(Clock{}, running(0), t0)
	c, _, at := run(c, t0, 9, running(0), 5*mib)
	c, _ = Tick(c, running(1), at.Add(time.Minute))
	if c.NoSeeds != 0 {
		t.Fatalf("a connected seeder resets: %v", c.NoSeeds)
	}
	if _, v, end := run(c, at.Add(time.Minute), 9, running(0), 5*mib); v != Quiet {
		t.Fatalf("starved again too soon at %v", end.Sub(t0))
	}
}

func TestStarvedTooSlowAfterTwentyMinutes(t *testing.T) {
	c, _ := Tick(Clock{}, running(3), t0)
	_, v, at := run(c, t0, 60, running(3), 60*1024) // 1 KiB/s
	if v != Starved || at.Sub(t0) != 20*time.Minute {
		t.Fatalf("%v at %v", v, at.Sub(t0))
	}
	c, _ = Tick(Clock{}, running(3), t0)
	if _, v, at := run(c, t0, 60, running(3), 3*60*1024); v != Quiet { // 3 KiB/s
		t.Fatalf("fast enough, starved at %v", at.Sub(t0))
	}
}

func TestAMagnetWithoutMetadataGetsFortyMinutes(t *testing.T) {
	l := running(3)
	l.Live.Size = 0
	c, _ := Tick(Clock{}, l, t0)
	_, v, at := run(c, t0, 60, l, 0)
	if v != Starved || at.Sub(t0) != 40*time.Minute {
		t.Fatalf("%v at %v", v, at.Sub(t0))
	}
}

func TestTheClockCountsOnlyWhileRunningAndAcrossShortGaps(t *testing.T) {
	c, _ := Tick(Clock{}, running(0), t0)
	c, _ = Tick(c, running(0), t0.Add(4*time.Minute))
	if c.Run != 4*time.Minute || c.NoSeeds != 4*time.Minute {
		t.Fatalf("a 4-minute gap counts: %+v", c)
	}
	c, _ = Tick(c, running(0), t0.Add(4*time.Minute+5*time.Minute+time.Second))
	if c.Run != 4*time.Minute {
		t.Fatalf("a gap over 5 minutes (a restart) only re-anchors: %v", c.Run)
	}
	queued := running(0)
	queued.Live.Running = false
	c, _ = Tick(c, queued, t0.Add(10*time.Minute))
	if c.Run != 4*time.Minute || c.Idle == 0 {
		t.Fatalf("not run: not counted, idle grows: %+v", c)
	}
	lost := Look{}
	before := c
	c, v := Tick(c, lost, t0.Add(11*time.Minute))
	if v != Quiet || c != before {
		t.Fatalf("a download the client does not list changes nothing: %+v", c)
	}
}

func TestIdleForAnHourIsNotedOnceAndTheClockWaits(t *testing.T) {
	q := running(0)
	q.Live.Running = false
	c, _ := Tick(Clock{}, q, t0)
	c, v, at := run(c, t0, 90, q, 0)
	if v != IdleNoted || at.Sub(t0) != time.Hour || !c.IdleNoted {
		t.Fatalf("%v at %v", v, at.Sub(t0))
	}
	if _, v, _ := run(c, at, 90, q, 0); v != Quiet {
		t.Fatalf("noted once only: %v", v)
	}
	c, _ = Tick(c, running(2), at.Add(time.Minute))
	if c.IdleNoted || c.Idle != 0 {
		t.Fatalf("running again clears the note: %+v", c)
	}
}

func TestOnStarvedClimbsTheLadder(t *testing.T) {
	for _, tc := range []struct {
		step    Step
		waiting bool
		want    Action
	}{
		{StepPinned, false, ActSearch},
		{StepMoreSeeders, false, ActAsk},
		{StepAsked, false, ActList},
		{StepAsked, true, ActNone},
		{StepListed, false, ActNone},
	} {
		if got := OnStarved(tc.step, tc.waiting); got != tc.want {
			t.Errorf("%s waiting=%v: %v, want %v", tc.step, tc.waiting, got, tc.want)
		}
	}
}

func TestTheEdgesOfTheClock(t *testing.T) {
	if !(Scrape{OK: true, Seeders: 1, At: t0}).fresh(t0.Add(ScrapeFreshFor)) {
		t.Fatal("a scrape ScrapeFreshFor old is still fresh")
	}
	idle := Clock{Idle: 30 * time.Minute, Measure: rotation.Record{LastSeen: t0}}
	if c, _ := Tick(idle, running(1), t0); c.Idle != 30*time.Minute {
		t.Fatalf("a reading at the same instant counts nothing: %v", c.Idle)
	}
	if c, _ := Tick(idle, running(1), t0.Add(time.Nanosecond)); c.Idle != 0 || c.Run != time.Nanosecond {
		t.Fatalf("any time later counts: %+v", c)
	}
	if c, _ := Tick(idle, running(1), t0.Add(rotation.MaxGap)); c.Run != rotation.MaxGap {
		t.Fatalf("a gap of exactly MaxGap counts: %v", c.Run)
	}
	seeded := Clock{NoSeeds: 5 * time.Minute, Scrape: Scrape{OK: true, Seeders: 1, At: t0}, Measure: rotation.Record{LastSeen: t0}}
	if c, _ := Tick(seeded, running(0), t0.Add(time.Minute)); c.NoSeeds != 0 {
		t.Fatalf("one scraped seeder holds the count back: %v", c.NoSeeds)
	}
	atFloor := Clock{Run: SlowAfter, Measure: rotation.Record{Rate: rotation.Floor}}
	if v := atFloor.verdict(running(1).Live); v != Quiet {
		t.Fatalf("a rate at the floor is not too slow: %v", v)
	}
}
