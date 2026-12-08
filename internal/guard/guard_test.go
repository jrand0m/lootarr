// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package guard

import (
	"sync"
	"testing"
)

func TestDoHoldsTheLockAndReleasesIt(t *testing.T) {
	var mu sync.Mutex
	ran := false
	Do(&mu, func() {
		if mu.TryLock() {
			t.Fatal("lock not held while f runs")
		}
		ran = true
	})
	if !ran {
		t.Fatal("f did not run")
	}
	if !mu.TryLock() {
		t.Fatal("lock still held after Do")
	}
}

func TestReadReturnsTheResultHoldingTheLock(t *testing.T) {
	var mu sync.Mutex
	got := Read(&mu, func() bool { return !mu.TryLock() })
	if !got {
		t.Fatal("lock not held while f runs")
	}
	if !mu.TryLock() {
		t.Fatal("lock still held after Read")
	}
}
