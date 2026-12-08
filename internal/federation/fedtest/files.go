// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"context"
	"os"
	"slices"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/guard"
)

// Files is a node's fake record of imported files.
type Files struct {
	mu     sync.Mutex
	next   int64
	byItem map[domain.ItemRef][]domain.LibraryFile
	byID   map[int64]domain.LibraryFile
}

// NewFiles records no files.
func NewFiles() *Files {
	return &Files{byItem: map[domain.ItemRef][]domain.LibraryFile{}, byID: map[int64]domain.LibraryFile{}}
}

// Add records the file at path, which exists, as imported for item.
func (f *Files) Add(item domain.ItemRef, path, quality string) domain.LibraryFile {
	fi, _ := os.Stat(path)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	lf := domain.LibraryFile{ID: f.next, Item: item, Path: path, Quality: quality}
	if fi != nil {
		lf.Size = fi.Size()
	}
	f.byItem[item] = append(f.byItem[item], lf)
	f.byID[lf.ID] = lf
	return lf
}

// FilesOf lists an item's files.
func (f *Files) FilesOf(_ context.Context, item domain.ItemRef) ([]domain.LibraryFile, error) {
	return guard.Read(&f.mu, func() []domain.LibraryFile { return slices.Clone(f.byItem[item]) }), nil
}

// File finds a file by id.
func (f *Files) File(_ context.Context, id int64) (domain.LibraryFile, bool, error) {
	return lookup(&f.mu, f.byID, id)
}
