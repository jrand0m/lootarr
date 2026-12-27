// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package filecheck notices tracked library files that are gone from disk.
// A file counts as missing only when the file system says it does not exist
// and the root folder that holds it is available: it exists, is a directory,
// can be listed and lists at least one entry (an empty root folder that still
// tracks files is most likely an unmounted mount point). A missing file's
// record is released, the items that pointed at it lose their file, and
// file.deleted (reason missing) is published, so monitored items are wanted
// again and the backlog searches them. The rules here are pure; checker.go
// holds the file-system and store I/O.
package filecheck

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
)

// Verdict is what a stat result says about a tracked file.
type Verdict int

const (
	// Present: the file exists.
	Present Verdict = iota
	// Missing: the file system says it does not exist.
	Missing
	// Unknown: any other error (permission, I/O, stale handle…); the file is left alone.
	Unknown
)

// Classify turns a stat error into a verdict: only "does not exist" is missing.
func Classify(err error) Verdict {
	switch {
	case err == nil:
		return Present
	case errors.Is(err, fs.ErrNotExist):
		return Missing
	}
	return Unknown
}

// Under reports whether path lies inside dir (dir itself excluded),
// comparing whole path components.
func Under(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// RootOf is the deepest configured root folder that holds path, found by
// walking up from the file's folder.
func RootOf(roots []string, path string) (string, bool) {
	byClean := make(map[string]string, len(roots))
	for _, r := range roots {
		byClean[filepath.Clean(r)] = r
	}
	for d := filepath.Dir(filepath.Clean(path)); ; {
		if r, ok := byClean[d]; ok {
			return r, true
		}
		up := filepath.Dir(d)
		if up == d {
			return "", false
		}
		d = up
	}
}

// Group sorts files by the root folder that holds them; every root gets an
// entry, and files outside every root are counted.
func Group(roots []string, files []domain.LibraryFile) (map[string][]domain.LibraryFile, int) {
	out := make(map[string][]domain.LibraryFile, len(roots))
	for _, r := range roots {
		out[r] = nil
	}
	outside := 0
	for _, f := range files {
		r, ok := RootOf(roots, f.Path)
		if !ok {
			outside++
			continue
		}
		out[r] = append(out[r], f)
	}
	return out, outside
}

// Count is one root folder's result.
type Count struct {
	Tracked     int    `json:"tracked"`
	Missing     int    `json:"missing"`  // confirmed absent
	Released    int    `json:"released"` // records dropped
	Unchecked   int    `json:"unchecked"`
	Unavailable string `json:"unavailable,omitempty"` // why the folder was not checked
	waits       bool   // its storage is away
}

// BulkMin is the smallest loss that counts as a mass loss.
const BulkMin = 10

// Bulk reports a mass loss: more than half of the tracked files, and at
// least BulkMin, missing at once.
func Bulk(c Count) bool {
	return c.Missing >= BulkMin && c.Missing*2 > c.Tracked
}

// Observe is the library-files health of a root folder after a check.
func Observe(c Count) health.Observation {
	switch {
	case c.Unavailable != "":
		return health.Observation{Class: health.ClassPath, Message: "not checked: " + c.Unavailable}
	case Bulk(c):
		return health.Observation{Class: health.ClassPath,
			Message: fmt.Sprintf("%d of %d tracked files were missing; their items are wanted again", c.Missing, c.Tracked)}
	}
	return health.Observation{OK: true}
}
