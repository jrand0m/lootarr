// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"sync"
	"time"
)

// Clock is the time the engine sees; tests move it by hand.
type Clock interface {
	Now() time.Time
	// Sleep waits for d or until ctx ends.
	Sleep(ctx context.Context, d time.Duration) error
}

// SystemClock is the real clock.
type SystemClock struct{}

// Now is the current local time.
func (SystemClock) Now() time.Time { return time.Now() }

// Sleep waits for d or until ctx ends.
func (SystemClock) Sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Bucket is a token bucket over bytes: it holds one second of the rate. A nil
// bucket does not limit.
type Bucket struct {
	mu     sync.Mutex
	clock  Clock
	rate   float64 // bytes per second
	tokens float64
	last   time.Time
}

// NewBucket limits to rate bytes per second; rate 0 or less does not limit.
func NewBucket(rate int64, clock Clock) *Bucket {
	if rate <= 0 {
		return nil
	}
	return &Bucket{clock: clock, rate: float64(rate), tokens: float64(rate), last: clock.Now()}
}

// Wait takes n bytes from the bucket, sleeping while it is in debt. A chunk
// larger than the burst goes through and the debt is waited off.
func (b *Bucket) Wait(ctx context.Context, n int) error {
	if b == nil {
		return nil
	}
	if d := b.reserve(n); d > 0 {
		return b.clock.Sleep(ctx, d)
	}
	return ctx.Err()
}

func (b *Bucket) reserve(n int) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.clock.Now()
	b.tokens = min(b.rate, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	b.last = now
	b.tokens -= float64(n)
	return time.Duration(max(0, -b.tokens) / b.rate * float64(time.Second))
}
