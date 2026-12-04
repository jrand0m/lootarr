package nice

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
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
	b.Run = func(_ context.Context, key int64, items []int64) {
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
	b.Start(ctx)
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

func TestBundlerStopsWithItsContext(t *testing.T) {
	b, runs, mu := newBundler(&clock{})
	b.Now = time.Now
	ctx, cancel := context.WithCancel(context.Background())
	b.Start(ctx)
	b.Add(1, 10) // due in 30 s
	cancel()
	b.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(*runs) != 0 || len(b.Pending()) != 1 {
		t.Errorf("runs %v pending %v", *runs, b.Pending())
	}
}
