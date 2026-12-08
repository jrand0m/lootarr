// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import "time"

// Backoff bounds: failures wait from baseDelay doubling up to maxDelay. The
// cap is short on purpose: where connectivity comes and goes, the bot must
// hear again within a minute of the network returning, and a request a
// minute while offline costs next to nothing.
const (
	baseDelay = time.Second
	maxDelay  = time.Minute
	// offlineAfter consecutive failures make the bot offline in health.
	offlineAfter = 3
)

// Delay is the wait before the next attempt after failures consecutive
// failures (pure apart from jitter, which returns a value in [0, n)). A wait
// the service asked for (retryAfter) is honoured with up to a tenth on top;
// otherwise the wait doubles from one second up to a minute and its
// upper half is random, so many instances do not retry in step.
func Delay(failures int, retryAfter time.Duration, jitter func(n int64) int64) time.Duration {
	if retryAfter > 0 {
		return retryAfter + time.Duration(jitter(int64(retryAfter/10)+1))
	}
	ceil := maxDelay
	if n := max(failures, 1) - 1; n < 7 { // 2^7 s is already past the cap
		ceil = min(baseDelay<<n, maxDelay)
	}
	half := ceil / 2
	return half + time.Duration(jitter(int64(ceil-half)+1))
}
