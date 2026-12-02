package peerdl

import (
	"context"
	"testing"
	"time"
)

var noon = time.Date(2026, 3, 10, 12, 0, 0, 0, time.Local)

func TestBucketLimitsTheRate(t *testing.T) {
	clock := newClock(noon)
	b := NewBucket(1<<20, clock) // 1 MiB/s
	for i := 0; i < 8; i++ {
		if err := b.Wait(context.Background(), 512<<10); err != nil {
			t.Fatal(err)
		}
	}
	// 4 MiB at 1 MiB/s, the first second is the burst
	if got := clock.since(noon); got < 2900*time.Millisecond || got > 3100*time.Millisecond {
		t.Fatalf("4 MiB took %v, want about 3s", got)
	}
}

func TestBucketRefillsWhileIdle(t *testing.T) {
	clock := newClock(noon)
	b := NewBucket(1000, clock)
	_ = b.Wait(context.Background(), 1000) // burst used
	clock.now = clock.now.Add(10 * time.Second)
	start := clock.Now()
	_ = b.Wait(context.Background(), 1000)
	if clock.since(start) != 0 {
		t.Fatalf("idle time must refill the bucket, waited %v", clock.since(start))
	}
	_ = b.Wait(context.Background(), 1000)
	if got := clock.since(start); got != time.Second {
		t.Fatalf("second chunk waited %v, want 1s", got)
	}
}

func TestBucketLargerThanBurstStillPasses(t *testing.T) {
	clock := newClock(noon)
	b := NewBucket(100, clock)
	if err := b.Wait(context.Background(), 1000); err != nil {
		t.Fatal(err)
	}
	if got := clock.since(noon); got != 9*time.Second {
		t.Fatalf("waited %v, want 9s (1000 bytes, 100 in the burst)", got)
	}
}

func TestNoLimitNeverWaits(t *testing.T) {
	clock := newClock(noon)
	for _, b := range []*Bucket{nil, NewBucket(0, clock)} {
		if err := b.Wait(context.Background(), 1<<30); err != nil {
			t.Fatal(err)
		}
	}
	if clock.since(noon) != 0 {
		t.Fatal("an unlimited bucket must not wait")
	}
}

func TestBucketStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := NewBucket(10, newClock(noon))
	_ = b.Wait(context.Background(), 10)
	if err := b.Wait(ctx, 10); err == nil {
		t.Fatal("a cancelled wait must fail")
	}
}

func TestParseWindow(t *testing.T) {
	for _, s := range []string{"22:00-06:00", "00:00-23:59", ""} {
		if _, err := ParseWindow(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"22:00", "24:00-06:00", "22:60-06:00", "ab", "22:00-06:00x", "1:00-2:00"} {
		if _, err := ParseWindow(s); err == nil {
			t.Errorf("%q must not parse", s)
		}
	}
}

func at(h, m int) time.Time { return time.Date(2026, 3, 10, h, m, 0, 0, time.Local) }

func TestWindowWait(t *testing.T) {
	cases := []struct {
		window string
		now    time.Time
		want   time.Duration
	}{
		{"", at(12, 0), 0},
		{"09:00-17:00", at(9, 0), 0},
		{"09:00-17:00", at(16, 59), 0},
		{"09:00-17:00", at(17, 0), 16 * time.Hour},
		{"09:00-17:00", at(8, 30), 30 * time.Minute},
		{"22:00-06:00", at(23, 0), 0},
		{"22:00-06:00", at(5, 59), 0},
		{"22:00-06:00", at(6, 0), 16 * time.Hour},
		{"22:00-06:00", at(12, 0), 10 * time.Hour},
		{"00:00-00:00", at(12, 0), 0},
	}
	for _, c := range cases {
		w, err := ParseWindow(c.window)
		if err != nil {
			t.Fatal(err)
		}
		if got := w.Wait(c.now); got != c.want {
			t.Errorf("%q at %v: wait %v, want %v", c.window, c.now.Format("15:04"), got, c.want)
		}
	}
}

func TestSystemClockSleepsAndStops(t *testing.T) {
	var c Clock = SystemClock{}
	before := c.Now()
	if err := c.Sleep(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if c.Now().Before(before) {
		t.Fatal("time went backwards")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Sleep(ctx, time.Hour); err == nil {
		t.Fatal("a cancelled sleep must return at once")
	}
}

func TestFailureReadsAsItsReason(t *testing.T) {
	if got := (&Failure{Reason: "disk full"}).Error(); got != "disk full" {
		t.Fatal(got)
	}
}
