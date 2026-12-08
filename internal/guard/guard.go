// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package guard runs code while holding a lock.
package guard

import "sync"

// Do runs f holding mu.
func Do(mu sync.Locker, f func()) {
	mu.Lock()
	defer mu.Unlock()
	f()
}

// Read is f's result, computed holding mu.
func Read[T any](mu sync.Locker, f func() T) T {
	mu.Lock()
	defer mu.Unlock()
	return f()
}
