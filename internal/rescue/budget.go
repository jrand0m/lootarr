// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"slices"
	"time"
)

// Search is one rescue search sent to the indexers anew.
type Search struct {
	At   time.Time
	Item string
}

// Budget keeps rescues polite: at most one search per item per PerItem and
// PerHour searches an hour over all items (one per step is the ladder's).
type Budget struct {
	PerItem time.Duration
	PerHour int
}

// DefaultBudget is one search per item per 30 minutes, six an hour.
var DefaultBudget = Budget{PerItem: 30 * time.Minute, PerHour: 6}

// Allow reports whether a search for item may go now; else when to retry.
func (b Budget) Allow(now time.Time, item string, past []Search) (bool, time.Time) {
	var retry time.Time
	var hour []time.Time
	for _, s := range past {
		if s.Item == item && now.Sub(s.At) < b.PerItem {
			retry = later(retry, s.At.Add(b.PerItem))
		}
		if now.Sub(s.At) < time.Hour {
			hour = append(hour, s.At)
		}
	}
	if len(hour) >= b.PerHour {
		slices.SortFunc(hour, time.Time.Compare)
		retry = later(retry, hour[len(hour)-b.PerHour].Add(time.Hour))
	}
	return retry.IsZero(), retry
}

func later(a, b time.Time) time.Time { return slices.MaxFunc([]time.Time{a, b}, time.Time.Compare) }
