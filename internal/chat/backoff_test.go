package chat

import (
	"testing"
	"time"
)

func none(int64) int64  { return 0 }
func top(n int64) int64 { return n - 1 }
func TestDelayDoublesToTheCapWithJitterInTheUpperHalf(t *testing.T) {
	cases := []struct {
		failures int
		low, hi  time.Duration
	}{{0, 500 * time.Millisecond, time.Second}, {1, 500 * time.Millisecond, time.Second}, {2, time.Second, 2 * time.Second},
		{4, 4 * time.Second, 8 * time.Second}, {9, 128 * time.Second, 256 * time.Second}, {10, 150 * time.Second, 5 * time.Minute}, {40, 150 * time.Second, 5 * time.Minute}}
	for _, c := range cases {
		if got := Delay(c.failures, 0, none); got != c.low {
			t.Errorf("failures %d low: %s", c.failures, got)
		}
		if got := Delay(c.failures, 0, top); got != c.hi {
			t.Errorf("failures %d high: %s", c.failures, got)
		}
	}
}

func TestDelayHonoursRetryAfter(t *testing.T) {
	if got := Delay(5, 30*time.Second, none); got != 30*time.Second {
		t.Fatal(got)
	}
	if got := Delay(5, 30*time.Second, top); got != 33*time.Second {
		t.Fatal(got)
	}
}
