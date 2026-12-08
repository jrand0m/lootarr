// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "testing"

func TestSearchBundledIsInHistoryAndStreamed(t *testing.T) {
	if EvSearchBundled != "search.bundled" || !EvSearchBundled.Known() || !EvSearchBundled.Persisted() || !EvSearchBundled.Streamed() {
		t.Fatal(EvSearchBundled)
	}
}
