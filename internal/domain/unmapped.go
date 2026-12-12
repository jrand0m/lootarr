// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "time"

// Confidence is how sure a suggestion is that a file belongs to its items.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"   // title, year and numbers agree
	ConfidenceMedium Confidence = "medium" // likely: a near year, several candidates or the folder only
	ConfidenceLow    Confidence = "low"    // only the item's own folder matches
	ConfidenceNone   Confidence = ""       // no suggestion
)

// Suggestion is one guess of the items a file found in a root folder
// belongs to: one movie, the episodes its name holds or one track (every
// track of an album for a single whole-album file).
type Suggestion struct {
	Items      []EventItem `json:"items"`
	Label      string      `json:"label"`
	Confidence Confidence  `json:"confidence"`
	Reasons    []string    `json:"reasons"`
	HasFile    bool        `json:"hasFile"` // an item already has a file: adopting replaces it
}

// UnmappedEntry is a media file in a root folder that no library file record
// holds, with what the scan suggests it is.
type UnmappedEntry struct {
	ID          int64        `json:"id"`
	Root        string       `json:"root"`
	Kind        MediaKind    `json:"kind"`
	Path        string       `json:"path"`
	Folder      string       `json:"folder"` // the file's folder relative to its root ("" at the top)
	Size        int64        `json:"size"`
	ModifiedAt  time.Time    `json:"modifiedAt"`
	FirstSeen   time.Time    `json:"firstSeen"`
	LastSeen    time.Time    `json:"lastSeen"`
	Suggestions []Suggestion `json:"suggestions"`
	Ignored     bool         `json:"ignored"`
	Available   bool         `json:"available"` // its root folder is reachable now (read time)
}

// Confidence is the top suggestion's confidence.
func (e UnmappedEntry) Confidence() Confidence {
	if len(e.Suggestions) == 0 {
		return ConfidenceNone
	}
	return e.Suggestions[0].Confidence
}
