package peerdl

import (
	"context"
	"fmt"
	"regexp"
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
	if b.tokens >= 0 {
		return 0
	}
	return time.Duration(-b.tokens / b.rate * float64(time.Second))
}

var windowRe = regexp.MustCompile(`^(\d\d):(\d\d)-(\d\d):(\d\d)$`)

// Window is the daily local-time span in which transfers may run. The zero
// value, and a window whose start equals its end, is always open.
type Window struct{ start, end int } // seconds since midnight

// ParseWindow reads "HH:MM-HH:MM"; the empty string is always open. An end
// before the start spans midnight.
func ParseWindow(s string) (Window, error) {
	if s == "" {
		return Window{}, nil
	}
	m := windowRe.FindStringSubmatch(s)
	if m == nil {
		return Window{}, fmt.Errorf("window %q must be HH:MM-HH:MM", s)
	}
	start, ok1 := clockSeconds(m[1], m[2])
	end, ok2 := clockSeconds(m[3], m[4])
	if !ok1 || !ok2 {
		return Window{}, fmt.Errorf("window %q has an invalid time", s)
	}
	return Window{start: start, end: end}, nil
}

func clockSeconds(h, m string) (int, bool) {
	var hh, mm int
	if _, err := fmt.Sscanf(h+" "+m, "%d %d", &hh, &mm); err != nil || hh > 23 || mm > 59 {
		return 0, false
	}
	return hh*3600 + mm*60, true
}

// Wait is how long until the window opens at now; zero while it is open.
func (w Window) Wait(now time.Time) time.Duration {
	if w.start == w.end {
		return 0
	}
	sod := now.Hour()*3600 + now.Minute()*60 + now.Second()
	if w.contains(sod) {
		return 0
	}
	return time.Duration((w.start-sod+86400)%86400) * time.Second
}

func (w Window) contains(sod int) bool {
	if w.start < w.end {
		return sod >= w.start && sod < w.end
	}
	return sod >= w.start || sod < w.end
}
