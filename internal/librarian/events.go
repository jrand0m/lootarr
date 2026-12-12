// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

// Events are the event types the librarian listens to.
func Events(t domain.EventType) bool {
	switch t {
	case domain.EvItemAdded, domain.EvItemDeleted, domain.EvImportCompleted, domain.EvFileDeleted, domain.EvFileRestored:
		return true
	}
	return false
}

// OnEvent marks the library changed, so the next scan recomputes kept
// suggestions; an import drops the entries of the files it now tracks, and
// a file restored for no item is listed at once.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	s.changed.Store(true)
	switch ev.Type {
	case domain.EvImportCompleted:
		s.dropImported(ctx, ev)
	case domain.EvFileRestored:
		if d, ok := ev.Data.(domain.FileEventData); ok && len(ev.Items) == 0 {
			s.listRestored(ctx, d.Path)
		}
	}
}

// dropImported removes the entries of the paths an import placed.
func (s *Service) dropImported(ctx context.Context, ev domain.Event) {
	d, ok := ev.Data.(domain.ImportEventData)
	if !ok {
		return
	}
	for _, it := range d.Outcome.Items {
		for _, p := range it.NewPaths {
			if err := s.write(func() error { return s.d.Entries.DeletePath(ctx, p) }); err != nil {
				s.d.Log.Warn("drop an adopted file from the unmapped list", "path", p, "err", err)
			}
		}
	}
}

// listRestored lists a restored file that went back to no item.
func (s *Service) listRestored(ctx context.Context, path string) {
	r, ok := s.rootOf(path)
	fi, err := os.Lstat(path)
	if !ok || err != nil || !unmapped.Scanned(r.Kind) || !unmapped.IsMedia(r.Kind, filepath.Base(path)) {
		return
	}
	now := s.d.Now()
	e := domain.UnmappedEntry{Root: r.Path, Kind: r.Kind, Path: path, Size: fi.Size(),
		ModifiedAt: fi.ModTime().UTC().Truncate(time.Millisecond), FirstSeen: now, LastSeen: now}
	if ix, err := s.index(ctx); err == nil {
		e.Suggestions = ix.Suggest(unmapped.File{Root: r.Path, Kind: r.Kind, Path: path, Alone: aloneOnDisk(r.Kind, path)})
	}
	if err := s.write(func() error { _, err := s.d.Entries.Upsert(ctx, e); return err }); err != nil {
		s.d.Log.Warn("list a restored file", "path", path, "err", err)
	}
}

// aloneOnDisk reports whether path is the only media file in its folder.
func aloneOnDisk(k domain.MediaKind, path string) bool {
	list, _ := os.ReadDir(filepath.Dir(path))
	n := 0
	for _, de := range list {
		if de.Type().IsRegular() && unmapped.IsMedia(k, de.Name()) {
			n++
		}
	}
	return n == 1
}
