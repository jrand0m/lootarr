// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// watchedFS is the local file system, noting the paths it stats and
// removes.
type watchedFS struct {
	OS
	stats, removes []string
}

func (w *watchedFS) Lstat(path string) (fs.FileInfo, error) {
	w.stats = append(w.stats, path)
	return w.OS.Lstat(path)
}

func (w *watchedFS) Remove(path string) error {
	w.removes = append(w.removes, path)
	return w.OS.Remove(path)
}

// watchFS rebuilds the keeper on a watched file system.
func (e *env) watchFS() *watchedFS {
	w := &watchedFS{}
	e.deps.FS = w
	e.svc = New(e.deps)
	return w
}

func TestEndedReadsOneStreamedStep(t *testing.T) {
	for _, tc := range []struct {
		name       string
		a, b       error
		done, same bool
		err        error
	}{
		{name: "more to come"},
		{name: "both at their end", a: io.EOF, b: io.ErrUnexpectedEOF, done: true, same: true},
		{name: "the second ends first", b: io.EOF, done: true},
		{name: "the first ends first", a: io.EOF, done: true},
		{name: "a read error after the end", a: io.EOF, b: errBoom, done: true, err: errBoom},
		{name: "a read error", a: errBoom, b: io.EOF, done: true, err: errBoom},
	} {
		done, same, err := ended(tc.a, tc.b)
		if done != tc.done || same != tc.same || !errors.Is(err, tc.err) || (err == nil) != (tc.err == nil) {
			t.Errorf("%s: done %v same %v err %v", tc.name, done, same, err)
		}
	}
}

func TestAComparisonPastTheBudgetIsNoMatch(t *testing.T) {
	e := newEnv(t)
	path := filepath.Join(e.save, "M/m.mkv")
	e.write(path, content(64<<10))
	open := func() File {
		f, err := os.Open(path)
		must(t, err)
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	for name, compare := range map[string]func(fa, fb File) (bool, error){
		"sampled":  func(fa, fb File) (bool, error) { return e.svc.sampled(e.ctx, &pass{}, fa, fb, 64<<10) },
		"streamed": func(fa, fb File) (bool, error) { return e.svc.streamed(e.ctx, &pass{}, fa, fb, 64<<10) },
	} {
		if same, err := compare(open(), open()); same || !errors.Is(err, errBudget) {
			t.Errorf("%s: same %v, err %v", name, same, err)
		}
	}
}

func TestEachCandidateIsComparedOnce(t *testing.T) {
	e := newEnv(t)
	lib := e.libraryFile("M/m.mkv", content(100), 0, "")
	got := e.svc.candidates(e.ctx, []candidate{{id: lib.ID, path: lib.Path}}, 100)
	if len(got) != 1 || got[0].id != lib.ID {
		t.Fatalf("candidates %+v", got)
	}
}

func TestACachedMatchIsNotReusedWhenTheTorrentFileChangedSize(t *testing.T) {
	e := newEnv(t)
	data := content(64 << 10)
	torrentPath := filepath.Join(e.save, "M/m.mkv")
	e.write(torrentPath, data)
	e.libraryFile("M/m.mkv", data, 0, "")
	cached := one(t, e.identify(e.files("M/m.mkv"), 1<<30))
	if cached.Class != lifecycle.ClassCopy {
		t.Fatalf("cached %+v", cached)
	}
	e.write(torrentPath, data+"x")
	must(t, os.Chtimes(torrentPath, cached.ModTime, cached.ModTime)) // the same time, another size
	info, err := os.Lstat(torrentPath)
	must(t, err)
	if !info.ModTime().Equal(cached.ModTime) {
		t.Fatalf("time %v, cached %v", info.ModTime(), cached.ModTime)
	}
	if e.svc.reusable(e.ctx, cached, info) {
		t.Fatal("a torrent file of another size reuses its cached match")
	}
}

func TestAFileNotInTheLibraryIsNeverStatted(t *testing.T) {
	e := newEnv(t)
	w := e.watchFS()
	if _, ok := e.svc.libraryInfo(e.ctx, 404); ok {
		t.Fatal("an unknown library file has a stat")
	}
	path := filepath.Join(e.save, "M/m.mkv")
	e.write(path, "x")
	if why := e.svc.recheckLibrary(e.ctx, path, lifecycle.FileVerdict{LibraryFile: 404, Size: 1}); why != "its library file is gone" {
		t.Fatalf("recheck: %q", why)
	}
	if len(w.stats) != 0 {
		t.Fatalf("stats %q", w.stats)
	}
}
