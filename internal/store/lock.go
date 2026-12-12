// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// ErrLocked says another lootarr process holds the data dir.
var ErrLocked = errors.New("another lootarr process is using")

// acquireLock takes an exclusive advisory lock on path; a second lootarr on
// the same data dir is refused. The OS drops the lock if the process dies,
// so a stale file never blocks a restart.
func acquireLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("data dir is not writable: %w", err)
	}
	busy, err := lockFile(f)
	if busy || err != nil {
		f.Close()
		if busy {
			return nil, fmt.Errorf("%w %s", ErrLocked, path)
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	_ = f.Truncate(0)
	_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	return f, nil
}

func releaseLock(f *os.File) {
	unlockFile(f)
	_ = f.Close()
}

// Exclusive runs fn while holding the instance lock of dir; ErrLocked when
// a running lootarr holds it.
func Exclusive(dir string, fn func() error) error {
	lock, err := acquireLock(filepath.Join(dir, LockFile))
	if err != nil {
		return err
	}
	defer releaseLock(lock)
	return fn()
}
