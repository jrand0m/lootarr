// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"testing"
	"time"
)

func TestBucketOfOneBytePerSecondLimits(t *testing.T) {
	clock := newClock(noon)
	b := NewBucket(1, clock)
	if err := b.Wait(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if got := clock.since(noon); got != 2*time.Second {
		t.Fatalf("3 bytes at 1 byte/s waited %v, want 2s", got)
	}
}

func TestBucketWaitsOffTheSmallestDebt(t *testing.T) {
	clock := newClock(noon)
	b := NewBucket(1_000_000_000, clock)
	if err := b.Wait(context.Background(), 1_000_000_001); err != nil {
		t.Fatal(err)
	}
	if got := clock.since(noon); got != time.Nanosecond {
		t.Fatalf("one byte over the burst waited %v, want 1ns", got)
	}
}

func TestCancelledWaitFailsEvenWithTokensLeft(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 64; i++ {
		b := NewBucket(1<<20, SystemClock{})
		if err := b.Wait(ctx, 1); err == nil {
			t.Fatal("a cancelled wait must fail")
		}
	}
}
