package fedtest

import (
	"context"
	"os"
	"slices"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Files is a node's fake record of imported files.
type Files struct {
	mu     sync.Mutex
	next   int64
	byItem map[domain.ItemRef][]domain.LibraryFile
}

// NewFiles records no files.
func NewFiles() *Files { return &Files{byItem: map[domain.ItemRef][]domain.LibraryFile{}} }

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
	return lf
}

// FilesOf lists an item's files.
func (f *Files) FilesOf(_ context.Context, item domain.ItemRef) ([]domain.LibraryFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.byItem[item]), nil
}

// File finds a file by id.
func (f *Files) File(_ context.Context, id int64) (domain.LibraryFile, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, files := range f.byItem {
		if i := slices.IndexFunc(files, func(lf domain.LibraryFile) bool { return lf.ID == id }); i >= 0 {
			return files[i], true, nil
		}
	}
	return domain.LibraryFile{}, false, nil
}
