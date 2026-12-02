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
