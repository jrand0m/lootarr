// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package daywindow is the daily local-time span "HH:MM-HH:MM" in which
// something may run; an end before the start spans midnight.
package daywindow

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

var form = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)-([01]\d|2[0-3]):([0-5]\d)$`)

// Window is a daily span. The zero value, and a window whose start equals
// its end, is always open.
type Window struct{ start, end int } // seconds since midnight

// Parse reads "HH:MM-HH:MM"; the empty string is always open.
func Parse(s string) (Window, error) {
	if s == "" {
		return Window{}, nil
	}
	m := form.FindStringSubmatch(s)
	if m == nil {
		return Window{}, fmt.Errorf("must be HH:MM-HH:MM, e.g. 22:00-06:00")
	}
	return Window{start: seconds(m[1], m[2]), end: seconds(m[3], m[4])}, nil
}

// seconds since midnight of digits the grammar already checked.
func seconds(h, m string) int {
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	return hh*3600 + mm*60
}

const day = 24 * 3600

// Wait is how long until the window opens at now; zero while it is open.
func (w Window) Wait(now time.Time) time.Duration {
	sod := now.Hour()*3600 + now.Minute()*60 + now.Second()
	span := (w.end - w.start + day) % day
	if span == 0 || (sod-w.start+day)%day < span {
		return 0
	}
	return time.Duration((w.start-sod+day)%day) * time.Second
}
