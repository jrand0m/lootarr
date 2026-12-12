// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "testing"

func TestDownloadAssignedIsInHistoryAndStreamed(t *testing.T) {
	if EvDownloadAssigned != "download.assigned" || !EvDownloadAssigned.Known() || !EvDownloadAssigned.Persisted() ||
		!EvDownloadAssigned.Streamed() {
		t.Fatal(EvDownloadAssigned)
	}
}
