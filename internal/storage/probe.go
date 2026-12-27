// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jrand0m/lootarr/internal/diskcall"
)

// Marker is the file a user puts into a folder to say it is the right one.
const Marker = ".lootarr-here"

// ownPrefix starts the names of lootarr's own hidden folders.
const ownPrefix = ".lootarr-"

// Read looks at a folder and at sample files expected in it. It may block
// for as long as the storage does: call it through diskcall.
func Read(path string, samples []string) Reading {
	st, err := os.Stat(path)
	switch {
	case err != nil:
		return Reading{Err: err}
	case !st.IsDir():
		return Reading{Err: diskcall.ErrNotDir}
	}
	r := Reading{Mount: mountPoint(path)}
	if r.Empty, r.Err = empty(path); r.Err != nil {
		return r
	}
	r.Marker = found(filepath.Join(path, Marker)) == 1
	r.Found = found(samples...)
	return r
}

// found counts the paths that are there.
func found(paths ...string) int {
	n := 0
	for _, p := range paths {
		if _, err := os.Lstat(p); err == nil {
			n++
		}
	}
	return n
}

// empty reports whether the folder holds nothing but lootarr's own hidden
// folders; it reads names only until it finds another.
func empty(path string) (bool, error) {
	d, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer d.Close()
	for {
		names, err := d.Readdirnames(16)
		for _, n := range names {
			if !strings.HasPrefix(n, ownPrefix) {
				return false, nil
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return err == nil, err
		}
	}
}

// mountPoint is the folder where the disk holding path is mounted: the
// highest parent on the same device.
func mountPoint(path string) string {
	path, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	dev, ok := deviceOf(path)
	if !ok {
		return filepath.VolumeName(path)
	}
	for {
		up := filepath.Dir(path)
		if d, ok := deviceOf(up); up == path || !ok || d != dev {
			return path
		}
		path = up
	}
}
