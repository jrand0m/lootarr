// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package daywindow

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, s := range []string{"22:00-06:00", "00:00-23:59", ""} {
		if _, err := Parse(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"22:00", "24:00-06:00", "22:60-06:00", "ab", "22:00-06:00x", "1:00-2:00", "2a:00-06:00"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("%q must not parse", s)
		}
	}
}

func at(h, m int) time.Time { return time.Date(2026, 3, 10, h, m, 0, 0, time.Local) }

func TestWait(t *testing.T) {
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
		{"09:30-17:45", at(9, 29), time.Minute},
		{"09:30-17:45", at(9, 29).Add(30 * time.Second), 30 * time.Second},
		{"09:30-17:45", at(17, 44), 0},
		{"09:30-17:45", at(17, 45), 15*time.Hour + 45*time.Minute},
		{"23:30-00:15", at(0, 14), 0},
		{"23:30-00:15", at(0, 15), 23*time.Hour + 15*time.Minute},
	}
	for _, c := range cases {
		w, err := Parse(c.window)
		if err != nil {
			t.Fatal(err)
		}
		if got := w.Wait(c.now); got != c.want {
			t.Errorf("%q at %v: wait %v, want %v", c.window, c.now.Format("15:04"), got, c.want)
		}
	}
}
