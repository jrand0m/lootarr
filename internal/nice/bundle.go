// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
	"slices"
	"sync"
	"time"
)

// Bundle is what was asked for under one key (a series, an artist) while
// it waited.
type Bundle[K comparable] struct {
	Key         K
	Items       []int64
	First, Last time.Time // first and latest addition
}

// due is when the bundle runs: QuietFor after the latest addition, but no
// later than WaitAtMost after the first.
func (b Bundle[K]) due(s Settings) time.Time {
	return minTime(b.Last.Add(s.QuietFor), b.First.Add(s.WaitAtMost))
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// Bundler gathers items asked for in quick succession under one key and runs
// each bundle once it is due, one bundle at a time, earliest due first. Its
// goroutine lives only while bundles are pending. A pending bundle is not
// kept across a restart.
type Bundler[K comparable] struct {
	Settings func() Settings
	Now      func() time.Time
	// run searches a due bundle's items (set by Start).
	run func(ctx context.Context, key K, items []int64)

	mu      sync.Mutex
	pending map[K]*Bundle[K]
	ctx     context.Context // set by Start
	running bool
	wg      sync.WaitGroup
}

// NewBundler returns a bundler; nil settings mean nice indexing is off.
func NewBundler[K comparable](settings func() Settings, now func() time.Time) *Bundler[K] {
	if settings == nil {
		settings = func() Settings { return Settings{} }
	}
	return &Bundler[K]{Settings: settings, Now: now}
}

// Start lets due bundles run with ctx through run; until then they only
// gather.
func (b *Bundler[K]) Start(ctx context.Context, run func(ctx context.Context, key K, items []int64)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ctx, b.run = ctx, run
	b.kick()
}

// Add asks for items under key.
func (b *Bundler[K]) Add(key K, items ...int64) {
	if len(items) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending == nil {
		b.pending = map[K]*Bundle[K]{}
	}
	now := b.Now()
	bd, ok := b.pending[key]
	if !ok {
		bd = &Bundle[K]{Key: key, First: now}
		b.pending[key] = bd
	}
	bd.Last = now
	for _, id := range items {
		if !slices.Contains(bd.Items, id) {
			bd.Items = append(bd.Items, id)
		}
	}
	b.kick()
}

// Remove takes items out of every pending bundle; an emptied bundle is
// dropped.
func (b *Bundler[K]) Remove(items ...int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for key, bd := range b.pending {
		bd.Items = slices.DeleteFunc(bd.Items, func(id int64) bool { return slices.Contains(items, id) })
		if len(bd.Items) == 0 {
			delete(b.pending, key)
		}
	}
}

// Drop forgets a pending bundle.
func (b *Bundler[K]) Drop(key K) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, key)
}

// Monitor applies a monitoring change the user made by hand while nice
// indexing is on (see Change); other events change nothing.
func (b *Bundler[K]) Monitor(ev domain.Event, groups []K, items []int64, wantedOf func(K) []int64, groupOf func(int64) (K, bool)) {
	data, _ := ev.Data.(domain.ItemEventData)
	if MonitoringChange(ev, data) && b.Settings().Enabled {
		b.Change(data.Monitored, groups, items, wantedOf, groupOf)
	}
}

// Change applies a monitoring change. Turned on, each group's wanted items
// (wantedOf) and each item still wanted (groupOf names its group) join their
// group's bundle; turned off, the items leave every bundle and the groups'
// bundles are dropped.
func (b *Bundler[K]) Change(on bool, groups []K, items []int64, wantedOf func(K) []int64, groupOf func(int64) (K, bool)) {
	if !on {
		b.Remove(items...)
		for _, g := range groups {
			b.Drop(g)
		}
		return
	}
	for _, g := range groups {
		b.Add(g, wantedOf(g)...)
	}
	for _, id := range items {
		if g, ok := groupOf(id); ok {
			b.Add(g, id)
		}
	}
}

// Pending returns the bundles waiting, earliest due first.
func (b *Bundler[K]) Pending() []Bundle[K] {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sorted()
}

func (b *Bundler[K]) sorted() []Bundle[K] {
	s := b.Settings()
	out := make([]Bundle[K], 0, len(b.pending))
	for _, bd := range b.pending {
		out = append(out, *bd)
	}
	slices.SortFunc(out, func(x, y Bundle[K]) int { return x.due(s).Compare(y.due(s)) })
	return out
}

// take removes and returns the bundles due at now, earliest first, and when
// the next one is due (false when none is left).
func (b *Bundler[K]) take(now time.Time) ([]Bundle[K], time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.Settings()
	var due []Bundle[K]
	for _, bd := range b.sorted() {
		if bd.due(s).After(now) {
			return due, bd.due(s), true
		}
		delete(b.pending, bd.Key)
		due = append(due, bd)
	}
	if len(due) == 0 {
		b.running = false // the goroutine ends: nothing is pending
	}
	return due, time.Time{}, false
}

// kick starts the goroutine unless it runs. A running goroutine needs no
// wake-up: an addition only ever makes a bundle due later than the one it
// sleeps for. The caller holds mu.
func (b *Bundler[K]) kick() {
	if b.ctx == nil || len(b.pending) == 0 || b.running {
		return
	}
	b.running = true
	b.wg.Add(1)
	go b.loop(b.ctx)
}

// loop runs due bundles until none is pending or ctx ends.
func (b *Bundler[K]) loop(ctx context.Context) {
	defer b.wg.Done()
	for {
		due, next, more := b.take(b.Now())
		for _, bd := range due {
			if ctx.Err() == nil {
				b.run(ctx, bd.Key, bd.Items)
			}
		}
		if len(due) > 0 {
			continue // a bundle may have been added while these ran
		}
		if !more || !b.sleep(ctx, next) {
			return
		}
	}
}

// sleep waits until next; false when ctx ended first (the goroutine then
// stops and a later Start runs the pending bundles).
func (b *Bundler[K]) sleep(ctx context.Context, next time.Time) bool {
	t := time.NewTimer(next.Sub(b.Now()))
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		b.mu.Lock()
		defer b.mu.Unlock()
		b.running = false
		return false
	}
}

// Wait blocks until the goroutine has stopped (tests and shutdown).
func (b *Bundler[K]) Wait() { b.wg.Wait() }

// GroupBy names an item's group from a lookup of the item: the groupOf of
// Change and Monitor.
func GroupBy[E any, K comparable](lookup func(int64) (E, bool), group func(E) K) func(int64) (K, bool) {
	return func(id int64) (K, bool) {
		e, ok := lookup(id)
		return group(e), ok
	}
}
