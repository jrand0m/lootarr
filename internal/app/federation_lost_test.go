// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import "testing"

func TestLostSinceReportsOnlyGrowth(t *testing.T) {
	if lostSince(3, 3) {
		t.Fatal("an unchanged count means nothing was lost")
	}
	if !lostSince(3, 4) {
		t.Fatal("a larger count means events were lost")
	}
}
