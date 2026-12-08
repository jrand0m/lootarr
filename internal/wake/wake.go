// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package wake holds the two small primitives background loops use to
// sleep without spinning: a coalescing wake-up signal and a sleep that ends
// early when its context does.
package wake

import (
	"context"
	"time"
)

// Signal wakes one waiting loop; signals sent while nobody waits collapse
// into one, so a sender never blocks.
type Signal chan struct{}

// New returns a signal that remembers one wake-up.
func New() Signal { return make(Signal, 1) }

// Poke wakes the loop, or leaves one wake-up pending.
func (s Signal) Poke() {
	select {
	case s <- struct{}{}:
	default:
	}
}

// Sleep waits for d or until ctx ends, whichever is first; it returns the
// context's error when it ended early. A wait of zero or less only reports
// whether ctx has ended.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
