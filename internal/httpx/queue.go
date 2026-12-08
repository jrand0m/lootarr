// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package httpx

import (
	"context"
	"fmt"
	"time"
)

// ErrQueued is returned instead of sending when the next request slot for a
// service (its learned pace or its host's rate) comes after the caller's
// deadline: the request was never sent and the slot is not kept for it.
type ErrQueued struct{ Until time.Time }

func (e ErrQueued) Error() string {
	return fmt.Sprintf("rate limited: queued for a request slot at %s, after the search deadline", e.Until.UTC().Format(time.RFC3339))
}

// HeldUntil is when the next request slot opens.
func (e ErrQueued) HeldUntil() time.Time { return e.Until }

type noticeKey struct{}

// WithQueueNotice returns a context whose requests call fn with the time
// their slot opens whenever they have to queue for a rate-limit slot.
func WithQueueNotice(ctx context.Context, fn func(until time.Time)) context.Context {
	return context.WithValue(ctx, noticeKey{}, fn)
}

// pastDeadline reports whether a wait outlasts the caller's deadline.
func pastDeadline(ctx context.Context, wait time.Duration) bool {
	dl, ok := ctx.Deadline()
	return ok && wait > time.Until(dl)
}

// waitSlot waits for a booked slot: past the caller's deadline it fails
// fast with ErrQueued, otherwise it announces the wait and sleeps.
func waitSlot(ctx context.Context, sleep func(context.Context, time.Duration) error, until time.Time, wait time.Duration) error {
	if pastDeadline(ctx, wait) {
		return ErrQueued{Until: until}
	}
	if fn, ok := ctx.Value(noticeKey{}).(func(time.Time)); ok {
		fn(until)
	}
	return sleep(ctx, wait)
}
