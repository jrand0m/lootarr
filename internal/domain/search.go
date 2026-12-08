// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "time"

// SearchState is an item's search record: when it was last searched, what
// that search found, and when it may be searched automatically again.
type SearchState struct {
	Item         ItemRef          `json:"item"`
	LastSearched *time.Time       `json:"lastSearched,omitempty"`
	NextEligible *time.Time       `json:"nextEligible,omitempty"`
	Misses       int              `json:"misses"` // searches in a row that grabbed nothing
	LastResult   *SearchEventData `json:"lastResult,omitempty"`
}
