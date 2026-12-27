// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wasm

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestAModuleMayNotKnowWhetherADownloadIsPaused(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		said            *bool
		paused, unknown bool
	}{{nil, false, true}, {&yes, true, false}, {&no, false, false}} {
		if s := snapshot(abi.Snapshot{Paused: tc.said}); s.Paused != tc.paused || s.PauseUnknown != tc.unknown {
			t.Errorf("%v: %+v", tc.said, s)
		}
	}
}

func TestWhenADownloadWasLastActive(t *testing.T) {
	if s := snapshot(abi.Snapshot{}); s.LastActivityAt != nil {
		t.Fatal(s.LastActivityAt)
	}
	if s := snapshot(abi.Snapshot{LastActivityAt: 1}); s.LastActivityAt == nil || !s.LastActivityAt.Equal(time.Unix(1, 0)) {
		t.Fatal(s.LastActivityAt)
	}
}
