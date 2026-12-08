// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/guard"
)

// Clock is a controllable clock: time moves only when Advance or Set is
// called, and timers fire then, in due order, on the caller's goroutine.
type Clock struct {
	mu     sync.Mutex
	now    time.Time
	seq    int
	timers []*timer
}

// NewClock starts at t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

// Now is the current simulated time.
func (c *Clock) Now() time.Time { return guard.Read(&c.mu, func() time.Time { return c.now }) }

// AfterFunc arms f to run once d has passed.
func (c *Clock) AfterFunc(d time.Duration, f func()) federation.Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	t := &timer{c: c, at: c.now.Add(d), seq: c.seq, f: f}
	c.timers = append(c.timers, t)
	return t
}

// Pending is the number of armed timers.
func (c *Clock) Pending() int { return guard.Read(&c.mu, func() int { return len(c.timers) }) }

// Advance moves time forward by d, firing every timer that falls due.
func (c *Clock) Advance(d time.Duration) { c.Set(c.Now().Add(d)) }

// Set moves time to t (never backwards), firing every timer due by then.
// Timers armed by a firing timer fire too when they fall due before t.
func (c *Clock) Set(t time.Time) {
	for {
		next := c.nextDue(t)
		if next == nil {
			break
		}
		next.f()
	}
	guard.Do(&c.mu, func() { c.now = later(c.now, t) })
}

// nextDue removes and returns the earliest timer due by t, moving the clock
// to its time.
func (c *Clock) nextDue(t time.Time) *timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	sort.SliceStable(c.timers, func(i, j int) bool {
		a, b := c.timers[i], c.timers[j]
		return a.at.Before(b.at) || a.at.Equal(b.at) && a.seq < b.seq
	})
	if len(c.timers) == 0 || c.timers[0].at.After(t) {
		return nil
	}
	next := c.timers[0]
	c.timers = c.timers[1:]
	c.now = later(c.now, next.at)
	return next
}

// later is the later of a and b; a when they are equal.
func later(a, b time.Time) time.Time { return slices.MaxFunc([]time.Time{a, b}, time.Time.Compare) }

type timer struct {
	c   *Clock
	at  time.Time
	seq int
	f   func()
}

// Stop disarms the timer; false when it already fired or was stopped.
func (t *timer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	for i, o := range t.c.timers {
		if o == t {
			t.c.timers = append(t.c.timers[:i], t.c.timers[i+1:]...)
			return true
		}
	}
	return false
}
