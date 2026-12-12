// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
)

// FileName is the current log file in the logs folder.
const FileName = "lootarr.log"

// rotator is the size-capped log file: lootarr.log, then lootarr.log.1 …
// up to files in all. Each line is one unbuffered write, so a crash loses
// nothing. Once a write or rotation fails the file stays off for the
// process and the error is reported once; the next start tries again.
type rotator struct {
	dir     string
	maxSize int64
	files   int
	f       *os.File
	size    int64
	err     error // why the file is off
	off     bool
}

func openRotator(dir string, maxSize int64, files int) *rotator {
	r := &rotator{dir: dir, maxSize: maxSize, files: files, off: files == 0}
	if !r.off {
		r.err = r.open(os.O_APPEND)
		r.off = r.err != nil
	}
	return r
}

func (r *rotator) name(n int) string {
	p := filepath.Join(r.dir, FileName)
	if n == 0 {
		return p
	}
	return p + "." + strconv.Itoa(n)
}

func (r *rotator) open(mode int) error {
	if err := os.MkdirAll(r.dir, 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(r.name(0), os.O_CREATE|os.O_WRONLY|mode, 0o640)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, st.Size()
	return nil
}

// prepare starts a new file when n more bytes would pass the cap; removed
// is the file that rotation deleted, if any. An error is returned only the
// first time the file fails.
func (r *rotator) prepare(n int) (rotated bool, removed string, err error) {
	if r.off || r.size == 0 || r.size+int64(n) <= r.maxSize {
		return false, "", nil
	}
	removed, err = r.rotate()
	return err == nil, removed, r.fail(err)
}

// rotate closes the file before renaming (Windows cannot rename an open
// file), shifts every file one up and drops the oldest.
func (r *rotator) rotate() (string, error) {
	if err := r.f.Close(); err != nil {
		return "", err
	}
	oldest := r.name(r.files - 1)
	removed := ""
	if _, err := os.Stat(oldest); err == nil {
		if err := os.Remove(oldest); err != nil {
			return "", err
		}
		removed = oldest
	}
	for i := r.files - 2; i >= 0; i-- {
		if err := os.Rename(r.name(i), r.name(i+1)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return removed, r.open(os.O_TRUNC)
}

// write appends p; only the first failure is returned.
func (r *rotator) write(p []byte) error {
	if r.off {
		return nil
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return r.fail(err)
}

func (r *rotator) fail(err error) error {
	if err == nil {
		return nil
	}
	r.err, r.off = err, true
	if r.f != nil {
		_ = r.f.Close()
	}
	return err
}

// path is the current file while it is being written.
func (r *rotator) path() (string, bool) {
	if r.off {
		return "", false
	}
	return r.name(0), true
}

func (r *rotator) close() {
	if !r.off {
		_ = r.f.Close()
		r.off = true
	}
}
