// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

type ran struct {
	key   int64
	items []int64
	at    time.Time
}

func newBundler(c *clock) (*Bundler[int64], *[]ran, *sync.Mutex) {
	var mu sync.Mutex
	var runs []ran
	b := &Bundler[int64]{Settings: Defaults, Now: func() time.Time { mu.Lock(); defer mu.Unlock(); return c.t }}
	b.run = func(_ context.Context, key int64, items []int64) {
		mu.Lock()
		defer mu.Unlock()
		runs = append(runs, ran{key, items, c.t})
	}
	return b, &runs, &mu
}

func at(c *clock, t0 time.Time, d time.Duration) { c.t = t0.Add(d) }

func TestBundleWaitsForQuietThenRuns(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	t0 := c.t
	b, _, _ := newBundler(c)
	b.Add(7, 101, 102) // season 23 clicked
	at(c, t0, 10*time.Second)
	b.Add(7, 201) // season 19
	at(c, t0, 24*time.Second)
	b.Add(7, 301, 101) // season 30 (101 again)
	b.Add(8)           // nothing asked: no bundle
	if due, next, more := b.take(t0.Add(53 * time.Second)); len(due) != 0 || !more || !next.Equal(t0.Add(54*time.Second)) {
		t.Fatalf("ran early: %v next %v", due, next)
	}
	due, _, more := b.take(t0.Add(54 * time.Second))
	if len(due) != 1 || more || due[0].Key != 7 || !slices.Equal(due[0].Items, []int64{101, 102, 201, 301}) {
		t.Fatalf("due %+v more %v", due, more)
	}
}

func TestBundleRunsAtMostTwoMinutesAfterFirstClick(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	t0 := c.t
	b, _, _ := newBundler(c)
	for i := range 6 { // a click every 20 s, the last at 100 s
		at(c, t0, time.Duration(i)*20*time.Second)
		b.Add(1, int64(i))
	}
	if due, _, _ := b.take(t0.Add(2*time.Minute - time.Second)); len(due) != 0 {
		t.Fatal("ran before the cap")
	}
	if due, _, _ := b.take(t0.Add(2 * time.Minute)); len(due) != 1 || len(due[0].Items) != 6 {
		t.Fatalf("cap: %+v", due)
	}
}

func TestBundlesRunEarliestFirstAndRemoveDrops(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)}
	t0 := c.t
	b, _, _ := newBundler(c)
	b.Add(2, 20)
	at(c, t0, 5*time.Second)
	b.Add(1, 10, 11)
	b.Add(3, 30)
	b.Add(4, 40)
	b.Remove(10)
	b.Remove(30)
	b.Remove(99)
	b.Drop(4)
	b.Drop(5)
	if p := b.Pending(); len(p) != 2 || p[0].Key != 2 || p[1].Key != 1 || !slices.Equal(p[1].Items, []int64{11}) {
		t.Fatalf("pending %+v", p)
	}
	due, _, _ := b.take(t0.Add(time.Hour))
	if len(due) != 2 || due[0].Key != 2 || due[1].Key != 1 {
		t.Fatalf("order %+v", due)
	}
	if len(b.Pending()) != 0 {
		t.Error("taken bundles still pending")
	}
}

func TestBundlerRunsInTheBackground(t *testing.T) {
	c := &clock{t: time.Now()}
	b, runs, mu := newBundler(c)
	b.Settings = func() Settings {
		s := Defaults()
		s.QuietFor, s.WaitAtMost = 20*time.Millisecond, time.Second
		return s
	}
	b.Now = time.Now
	b.Add(1, 10) // before Start: gathers only
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	if len(*runs) != 0 {
		t.Fatal("ran before Start")
	}
	mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b.Start(ctx, b.run)
	b.Add(2, 20)
	b.Add(2, 21) // wakes the running loop
	b.Wait()
	mu.Lock()
	got := slices.Clone(*runs)
	mu.Unlock()
	if len(got) != 2 || got[0].key != 1 || got[1].key != 2 || !slices.Equal(got[1].items, []int64{20, 21}) {
		t.Fatalf("runs %+v", got)
	}
	b.Add(3, 30) // a new bundle starts the goroutine again
	b.Wait()
	mu.Lock()
	n := len(*runs)
	mu.Unlock()
	if n != 3 {
		t.Errorf("restart: %d runs", n)
	}
}

func TestBundlerStopsWithItsContextAndStartsAgain(t *testing.T) {
	b, runs, mu := newBundler(&clock{})
	b.Now = time.Now
	ctx, cancel := context.WithCancel(context.Background())
	b.Start(ctx, b.run)
	b.Add(1, 10) // due in 30 s
	cancel()
	b.Wait()
	mu.Lock()
	if len(*runs) != 0 || len(b.Pending()) != 1 {
		t.Errorf("runs %v pending %v", *runs, b.Pending())
	}
	mu.Unlock()
	b.Settings = func() Settings { s := Defaults(); s.QuietFor = time.Millisecond; return s }
	again, stop := context.WithCancel(context.Background())
	defer stop()
	b.Start(again, b.run)
	b.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(*runs) != 1 {
		t.Errorf("a new start ran %d bundles", len(*runs))
	}
}

// One bundle runs at a time: a bundle added while another runs waits for it.
func TestBundlesRunOneAtATime(t *testing.T) {
	b := NewBundler[int64](func() Settings { s := Defaults(); s.QuietFor = time.Millisecond; return s }, time.Now)
	release := make(chan struct{})
	started := make(chan int64, 2)
	var mu sync.Mutex
	running, most := 0, 0
	run := func(_ context.Context, key int64, _ []int64) {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		started <- key
		if key == 1 {
			<-release
		}
		mu.Lock()
		running--
		mu.Unlock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b.Start(ctx, run)
	b.Add(1, 10)
	<-started // bundle 1 runs and holds
	b.Add(2, 20)
	time.Sleep(30 * time.Millisecond) // bundle 2 is long due
	select {
	case k := <-started:
		t.Fatalf("bundle %d ran while bundle 1 ran", k)
	default:
	}
	close(release)
	b.Wait()
	if most != 1 || len(started) != 1 {
		t.Errorf("at most %d at once, %d more ran", most, len(started))
	}
}

func TestChange(t *testing.T) {
	b, _, _ := newBundler(&clock{t: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)})
	wanted := map[int64][]int64{1: {10, 11}, 2: {20}}
	group := map[int64]int64{12: 1, 21: 2}
	wantedOf := func(g int64) []int64 { return wanted[g] }
	groupOf := func(id int64) (int64, bool) { g, ok := group[id]; return g, ok }
	b.Change(true, []int64{1}, []int64{12, 21, 99}, wantedOf, groupOf)
	p := b.Pending()
	slices.SortFunc(p, func(x, y Bundle[int64]) int { return int(x.Key - y.Key) })
	if len(p) != 2 || !slices.Equal(p[0].Items, []int64{10, 11, 12}) || !slices.Equal(p[1].Items, []int64{21}) {
		t.Fatalf("on: %+v", p)
	}
	b.Change(false, []int64{2}, []int64{11}, wantedOf, groupOf)
	p = b.Pending()
	if len(p) != 1 || p[0].Key != 1 || !slices.Equal(p[0].Items, []int64{10, 12}) {
		t.Fatalf("off: %+v", p)
	}
}

func TestMonitorOnlyForTheUsersChangesWhileOn(t *testing.T) {
	b := NewBundler[int64](nil, time.Now)
	wantedOf := func(int64) []int64 { return []int64{10} }
	groupOf := func(int64) (int64, bool) { return 1, true }
	on := domain.Event{Type: domain.EvItemUpdated, Actor: "user", Data: domain.ItemEventData{Monitored: true, Changed: []string{"monitored"}}}
	b.Monitor(on, []int64{1}, nil, wantedOf, groupOf)
	if len(b.Pending()) != 0 {
		t.Fatal("nil settings mean off")
	}
	b.Settings = Defaults
	b.Monitor(domain.Event{Type: domain.EvItemUpdated, Actor: "system", Data: on.Data}, []int64{1}, nil, wantedOf, groupOf)
	if len(b.Pending()) != 0 {
		t.Fatal("a system change bundled")
	}
	b.Monitor(on, []int64{1}, []int64{11}, wantedOf, groupOf)
	if p := b.Pending(); len(p) != 1 || !slices.Equal(p[0].Items, []int64{10, 11}) {
		t.Fatalf("pending %+v", p)
	}
}

func TestGroupBy(t *testing.T) {
	of := GroupBy(func(id int64) (string, bool) { return map[int64]string{1: "a"}[id], id == 1 }, func(s string) string { return s + "!" })
	if g, ok := of(1); !ok || g != "a!" {
		t.Errorf("%q %v", g, ok)
	}
	if _, ok := of(2); ok {
		t.Error("unknown item")
	}
}
