// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"time"

	"github.com/jrand0m/lootarr/internal/rotation"
)

// Thresholds of the starved clock: the rotation's floor and trial lengths,
// doubled for a fair test at the top of the queue.
const (
	NoSeedsAfter   = 10 * time.Minute
	SlowAfter      = 2 * rotation.Trial
	MagnetSlow     = 2 * rotation.MagnetTrial
	IdleAfter      = time.Hour
	ScrapeFreshFor = 30 * time.Minute
)

// Scrape is the latest tracker scrape of a download: OK when a tracker
// answered.
type Scrape struct {
	Seeders int       `json:"seeders"`
	OK      bool      `json:"ok"`
	At      time.Time `json:"at"`
}

// fresh reports a successful scrape at most ScrapeFreshFor old.
func (s Scrape) fresh(now time.Time) bool {
	return s.OK && !s.At.IsZero() && now.Sub(s.At) <= ScrapeFreshFor
}

// Look is one reading of a download in its client: Found when the client
// lists it.
type Look struct {
	Found bool
	Live  rotation.Live
}

// Clock measures one step of a priority: the running time, the running time
// with no connected seeder and the time the client did not run it, on the
// rotation's own measure (smoothed rate, gaps over rotation.MaxGap only
// re-anchor).
type Clock struct {
	Measure   rotation.Record `json:"measure"`
	Run       time.Duration   `json:"run"`
	NoSeeds   time.Duration   `json:"noSeeds"`
	Idle      time.Duration   `json:"idle"`
	IdleNoted bool            `json:"idleNoted"`
	Scrape    Scrape          `json:"scrape"`
}

// Verdict is what a reading decided.
type Verdict int

// Verdicts.
const (
	Quiet     Verdict = iota
	Starved           // no seeders or too slow: climb the ladder
	IdleNoted         // the client has not run it for an hour (once)
)

// Tick folds one reading into the clock. A download is starved when, counted
// only while the client runs it, it had no connected seeder for
// NoSeedsAfter (unless a fresh successful scrape shows seeders), or after
// SlowAfter (MagnetSlow without metadata) its smoothed rate is below the
// rotation's floor.
func Tick(c Clock, l Look, now time.Time) (Clock, Verdict) {
	if !l.Found {
		return c, Quiet
	}
	prev := c.Measure.LastSeen
	c.Measure = rotation.Observe(c.Measure, l.Live, now)
	if dt := now.Sub(prev); !prev.IsZero() && dt > 0 && dt <= rotation.MaxGap {
		c = c.count(l.Live, dt, now)
	}
	v := c.verdict(l.Live)
	return c, v
}

func (c Clock) count(l rotation.Live, dt time.Duration, now time.Time) Clock {
	if !l.Running {
		c.Idle += dt
		return c
	}
	c.Idle, c.IdleNoted = 0, false
	c.Run += dt
	c.NoSeeds += dt
	if l.Seeders > 0 || (c.Scrape.fresh(now) && c.Scrape.Seeders > 0) {
		c.NoSeeds = 0
	}
	return c
}

func (c *Clock) verdict(l rotation.Live) Verdict {
	switch {
	case c.NoSeeds >= NoSeedsAfter || (c.Run >= slowAfter(l) && c.Measure.Rate < rotation.Floor):
		return Starved
	case c.Idle >= IdleAfter && !c.IdleNoted:
		c.IdleNoted = true
		return IdleNoted
	}
	return Quiet
}

func slowAfter(l rotation.Live) time.Duration { return 2 * rotation.TrialOf(l) }
