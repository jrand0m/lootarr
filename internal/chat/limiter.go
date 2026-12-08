// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import "time"

// limiter is a per-user token bucket: perMinute commands a minute with a
// small burst. A user over the limit is told once, then ignored until the
// bucket refills.
type limiter struct {
	perMinute int
	burst     float64
	users     map[int64]*bucket
}

type bucket struct {
	tokens float64
	at     time.Time
	warned bool
}

// maxBurst is the most commands accepted at once: enough for a search,
// a pick and a profile followed by a removal and its confirmation.
const maxBurst = 10

func newLimiter(perMinute int) *limiter {
	perMinute = max(perMinute, 1)
	return &limiter{perMinute: perMinute, burst: float64(min(perMinute, maxBurst)), users: map[int64]*bucket{}}
}

// allow takes one token for user; warn is true for the first refusal since
// the last accepted command.
func (l *limiter) allow(user int64, now time.Time) (ok, warn bool) {
	b, seen := l.users[user]
	if !seen {
		b = &bucket{tokens: l.burst, at: now}
		l.users[user] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.at).Minutes()*float64(l.perMinute))
	b.at = now
	if b.tokens >= 1 {
		b.tokens--
		b.warned = false
		return true, false
	}
	warn = !b.warned
	b.warned = true
	return false, warn
}
