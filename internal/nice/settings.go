// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import "time"

// Settings are the nice-indexing settings (automation.niceIndexing).
type Settings struct {
	Enabled bool
	// QuietFor is how long a bundle waits after its last addition;
	// WaitAtMost how long after its first.
	QuietFor, WaitAtMost time.Duration
	// KeepResults is how long an answer is used; MaxResults how many are kept.
	KeepResults time.Duration
	MaxResults  int
	// SeriesResults is the most releases a series-level search asks for.
	SeriesResults int
	// RefreshSwarmAfter is the age of a used answer after which the seeder
	// counts of its public torrents are asked from their trackers.
	RefreshSwarmAfter time.Duration
}

// Defaults are the settings when the configuration names none.
func Defaults() Settings {
	return Settings{Enabled: true, QuietFor: 30 * time.Second, WaitAtMost: 2 * time.Minute, KeepResults: 24 * time.Hour,
		MaxResults: 2000, SeriesResults: 300, RefreshSwarmAfter: time.Hour}
}
