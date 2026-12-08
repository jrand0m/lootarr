// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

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
