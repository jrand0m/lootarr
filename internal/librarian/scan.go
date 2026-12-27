// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/unmapped"
)

// pass is the state one scan shares across its root folders.
type pass struct {
	now       time.Time
	refresh   bool                // the library changed: recompute kept suggestions
	tracked   map[string]struct{} // library file paths
	downloads []string            // content paths of queued downloads
	ix        *unmapped.Index     // built when a root needs suggestions
}

// Scan walks every reachable root folder, stores the media files no item
// holds with their suggestions, drops the entries whose file went away or got
// an item, and reports the counts. It reads directory entries only and opens
// no file. An unreachable root keeps its entries.
func (s *Service) Scan(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.d.Now()
	p := &pass{now: start, refresh: s.changed.Swap(false), tracked: map[string]struct{}{}}
	err := s.prepare(ctx, p)
	report := domain.ScanReport{Reason: ScanReason}
	for _, r := range s.d.Roots() {
		if err != nil {
			break
		}
		if !unmapped.Scanned(r.Kind) {
			continue
		}
		var sr domain.ScanRoot
		sr, err = s.scanRoot(ctx, r, p)
		report.Roots = append(report.Roots, sr)
		report.Added, report.Removed = report.Added+sr.Added, report.Removed+sr.Removed
		if !sr.Available {
			report.Unavailable++
		}
	}
	if err != nil {
		s.changed.Store(s.changed.Load() || p.refresh) // the next scan finishes the refresh
		return err
	}
	return s.finish(ctx, report, start)
}

// prepare reads the tracked paths and the download folders.
func (s *Service) prepare(ctx context.Context, p *pass) error {
	if err := s.d.Tracked(ctx, func(path string) { p.tracked[filepath.Clean(path)] = struct{}{} }); err != nil {
		return err
	}
	dl, err := s.d.Downloads(ctx)
	for _, d := range dl {
		if d != "" {
			p.downloads = append(p.downloads, filepath.Clean(d))
		}
	}
	return err
}

// finish counts the list, logs the scan and publishes its report.
func (s *Service) finish(ctx context.Context, report domain.ScanReport, start time.Time) error {
	sum, err := s.d.Entries.Summary(ctx)
	if err != nil {
		return err
	}
	report.Unmapped, report.Ignored = sum.Count, sum.Ignored
	report.TookMS = s.d.Now().Sub(start).Milliseconds()
	s.d.Log.Info("library scanned", "unmapped", report.Unmapped, "added", report.Added, "removed", report.Removed,
		"ignored", report.Ignored, "unavailable", report.Unavailable, "tookMs", report.TookMS)
	s.publish(domain.EvLibraryScanned, "automation", nil, report)
	return nil
}

// scanRoot scans one root folder and applies what changed.
func (s *Service) scanRoot(ctx context.Context, r Root, p *pass) (domain.ScanRoot, error) {
	sr := domain.ScanRoot{Path: r.Path, Kind: r.Kind}
	if s.d.Probe(r.Path) != nil {
		return sr, nil
	}
	seen, media, err := walk(r, p)
	if err != nil {
		return sr, err
	}
	if s.d.Probe(r.Path) != nil {
		return sr, nil // lost while it was read: what is missing now is not gone
	}
	sr.Available = true
	sr.Files, sr.Unmapped = media.total, len(seen)
	stored, err := s.stored(ctx, r.Path, p.refresh)
	if err != nil {
		return sr, err
	}
	c := unmapped.Diff(stored, seen, true, p.now)
	sr.Added, sr.Removed = len(c.Add), len(c.Remove)
	return sr, s.apply(ctx, r, c, p, media)
}

// stored lists a root folder's entries: in full when their suggestions are
// recomputed, else only what the comparison needs.
func (s *Service) stored(ctx context.Context, root string, full bool) ([]domain.UnmappedEntry, error) {
	if full {
		return s.d.Entries.ByRoot(ctx, root)
	}
	return s.d.Entries.Marks(ctx, root)
}

// apply writes one root folder's changes: new files with their suggestions,
// changed files and entries last seen long ago, and, after the library
// changed, the entries whose suggestions changed; an unchanged folder
// writes nothing.
func (s *Service) apply(ctx context.Context, r Root, c unmapped.Changes, p *pass, media folderCounts) error {
	if len(c.Add) > 0 || p.refresh {
		if err := s.ensureIndex(ctx, p); err != nil {
			return err
		}
	}
	suggest := func(e domain.UnmappedEntry) []domain.Suggestion {
		return p.ix.Suggest(unmapped.File{Root: r.Path, Kind: r.Kind, Path: e.Path, Alone: media.alone(e.Path)})
	}
	fresh := added(r, c.Add, p.now, suggest)
	seen := seenAgain(c, p.now)
	if p.refresh {
		fresh = append(fresh, unmapped.Refresh(seen, suggest)...)
		fresh = append(fresh, unmapped.Refresh(c.Unchanged, suggest)...)
	}
	return s.store(ctx, fresh, seen, c.Remove)
}

// added are the entries of files found for the first time.
func added(r Root, found []unmapped.Seen, now time.Time, suggest func(domain.UnmappedEntry) []domain.Suggestion) []domain.UnmappedEntry {
	out := make([]domain.UnmappedEntry, 0, len(found))
	for _, a := range found {
		e := domain.UnmappedEntry{Root: r.Path, Kind: r.Kind, Path: a.Path, Size: a.Size, ModifiedAt: a.ModifiedAt, FirstSeen: now, LastSeen: now}
		e.Suggestions = suggest(e)
		out = append(out, e)
	}
	return out
}

// seenAgain are the changed files and the entries last seen long ago, seen now.
func seenAgain(c unmapped.Changes, now time.Time) []domain.UnmappedEntry {
	out := make([]domain.UnmappedEntry, 0, len(c.Update)+len(c.Touch))
	for _, u := range c.Update {
		e := u.Entry
		e.Size, e.ModifiedAt = u.Seen.Size, u.Seen.ModifiedAt
		out = append(out, e)
	}
	out = append(out, c.Touch...)
	for i := range out {
		out[i].LastSeen = now
	}
	return out
}

// store upserts the fresh entries, marks the seen ones and deletes the gone ones.
func (s *Service) store(ctx context.Context, fresh, seen, gone []domain.UnmappedEntry) error {
	if _, err := s.d.Entries.UpsertAll(ctx, fresh); err != nil {
		return err
	}
	if err := s.d.Entries.Seen(ctx, seen); err != nil {
		return err
	}
	ids := make([]int64, len(gone))
	for i, e := range gone {
		ids[i] = e.ID
	}
	return s.d.Entries.Delete(ctx, ids...)
}

// ensureIndex builds the pass's suggestion index once.
func (s *Service) ensureIndex(ctx context.Context, p *pass) error {
	if p.ix != nil {
		return nil
	}
	ix, err := s.index(ctx)
	p.ix = ix
	return err
}

// folderCounts counts media files per folder, tracked ones included.
type folderCounts struct {
	total int
	dirs  map[string]int
}

// alone reports whether path is the only media file in its folder.
func (f folderCounts) alone(path string) bool { return f.dirs[filepath.Dir(path)] == 1 }

// walk lists the media files of a root folder that no item holds and no
// queued download is writing, without opening any of them.
func walk(r Root, p *pass) ([]unmapped.Seen, folderCounts, error) {
	w := &walker{r: r, p: p, media: folderCounts{dirs: map[string]int{}}}
	err := filepath.WalkDir(r.Path, w.visit)
	return w.seen, w.media, err
}

// walker collects one root folder's media files.
type walker struct {
	r     Root
	p     *pass
	seen  []unmapped.Seen
	media folderCounts
}

func (w *walker) visit(path string, de fs.DirEntry, err error) error {
	if err != nil || path == w.r.Path {
		return nil // an unreadable folder is passed over
	}
	if de.IsDir() && downloading(w.p.downloads, path) {
		return filepath.SkipDir
	}
	if skip, ret := unmapped.Skip(de); skip {
		return ret
	}
	if !de.Type().IsRegular() || !unmapped.IsMedia(w.r.Kind, de.Name()) || downloading(w.p.downloads, path) {
		return nil
	}
	w.count(path, de)
	return nil
}

// count counts a media file and keeps it when no item holds it.
func (w *walker) count(path string, de fs.DirEntry) {
	w.media.total++
	w.media.dirs[filepath.Dir(path)]++
	if _, ok := w.p.tracked[path]; ok {
		return
	}
	fi, err := de.Info()
	if err != nil {
		return // gone since the folder was read
	}
	w.seen = append(w.seen, unmapped.Seen{Path: path, Size: fi.Size(), ModifiedAt: fi.ModTime().UTC().Truncate(time.Millisecond)})
}

// downloading reports whether path is, or is inside, a queued download's content.
func downloading(downloads []string, path string) bool {
	for _, d := range downloads {
		if path == d || strings.HasPrefix(path, d+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
