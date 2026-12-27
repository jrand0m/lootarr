// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package filecheck

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
)

func TestClassifyTrustsOnlyNotExist(t *testing.T) {
	cases := []struct {
		err  error
		want Verdict
	}{
		{nil, Present},
		{&fs.PathError{Op: "stat", Path: "/x", Err: syscall.ENOENT}, Missing},
		{fs.ErrNotExist, Missing},
		{&fs.PathError{Op: "stat", Path: "/x", Err: syscall.EACCES}, Unknown},
		{&fs.PathError{Op: "stat", Path: "/x", Err: syscall.EIO}, Unknown},
		{&fs.PathError{Op: "stat", Path: "/x", Err: syscall.ENOTDIR}, Unknown},
		{errors.New("timeout"), Unknown},
	}
	for _, c := range cases {
		if got := Classify(c.err); got != c.want {
			t.Errorf("Classify(%v) = %d, want %d", c.err, got, c.want)
		}
	}
}

func TestUnderComparesWholeComponents(t *testing.T) {
	cases := []struct {
		dir, path string
		want      bool
	}{
		{"/media/tv", "/media/tv/Show/a.mkv", true},
		{"/media/tv/", "/media/tv/a.mkv", true},
		{"/media/tv", "/media/tv2/a.mkv", false},
		{"/media/tv", "/media/tv", false},
		{"/media/tv", "/media", false},
		{"/media/tv", "/media/a.mkv", false},
		{"/media/tv", "/media/tv/../movies/a.mkv", false},
		{"/media/tv", "relative/a.mkv", false},
		{"/media/tv", "/media/tv/..data/a.mkv", true},
	}
	for _, c := range cases {
		if got := Under(c.dir, c.path); got != c.want {
			t.Errorf("Under(%q, %q) = %v, want %v", c.dir, c.path, got, c.want)
		}
	}
}

func TestRootOfPicksTheLongestRoot(t *testing.T) {
	roots := []string{"/media", "/media/tv", "/music"}
	if r, ok := RootOf(roots, "/media/tv/Show/a.mkv"); !ok || r != "/media/tv" {
		t.Fatalf("got %q %v", r, ok)
	}
	if r, ok := RootOf(roots, "/media/movies/a.mkv"); !ok || r != "/media" {
		t.Fatalf("got %q %v", r, ok)
	}
	if r, ok := RootOf([]string{"/media/tv", "/media"}, "/media/tv/a.mkv"); !ok || r != "/media/tv" {
		t.Fatalf("order must not matter: %q %v", r, ok)
	}
	if r, ok := RootOf([]string{"/media/tv/"}, "/media/tv/a.mkv"); !ok || r != "/media/tv/" {
		t.Fatalf("the configured spelling is kept: %q %v", r, ok)
	}
	for _, p := range []string{"/other/a.mkv", "/media/tv2/a.mkv", "relative/a.mkv", "/media"} {
		if r, ok := RootOf(roots[1:], p); ok {
			t.Fatalf("%s is outside every root, got %q", p, r)
		}
	}
}

func TestGroupKeepsEveryRootAndCountsOutside(t *testing.T) {
	files := []domain.LibraryFile{{ID: 1, Path: "/a/x"}, {ID: 2, Path: "/b/y"}, {ID: 3, Path: "/a/z"}}
	g, outside := Group([]string{"/a", "/c"}, files)
	if outside != 1 || len(g) != 2 || len(g["/a"]) != 2 || g["/a"][1].ID != 3 {
		t.Fatalf("groups %v outside %d", g, outside)
	}
	if _, ok := g["/c"]; !ok {
		t.Fatal("an empty root must be listed")
	}
}

func TestBulkNeedsMoreThanHalfAndAMinimum(t *testing.T) {
	cases := []struct {
		c    Count
		want bool
	}{
		{Count{Tracked: 20, Missing: 10}, false},
		{Count{Tracked: 20, Missing: 11}, true},
		{Count{Tracked: 10, Missing: 10}, true},
		{Count{Tracked: 12, Missing: 9}, false},
		{Count{Tracked: 3049, Missing: 3024}, true},
	}
	for _, c := range cases {
		if got := Bulk(c.c); got != c.want {
			t.Errorf("Bulk(%+v) = %v", c.c, got)
		}
	}
}

func TestObserve(t *testing.T) {
	if o := Observe(Count{Tracked: 5, Missing: 1}); !o.OK {
		t.Fatalf("normal %+v", o)
	}
	o := Observe(Count{Tracked: 5, Unavailable: "the folder is missing"})
	if o.OK || o.Class != health.ClassPath || o.Message != "not checked: the folder is missing" {
		t.Fatalf("unavailable %+v", o)
	}
	o = Observe(Count{Tracked: 12, Missing: 11})
	if o.OK || o.Class != health.ClassPath || o.Message != "11 of 12 tracked files were missing; their items are wanted again" {
		t.Fatalf("bulk %+v", o)
	}
}

func TestProbeRoot(t *testing.T) {
	dir := t.TempDir()
	if err := ProbeRoot(filepath.Join(dir, "gone")); !errors.Is(err, ErrRootMissing) {
		t.Fatalf("missing: %v", err)
	}
	file := filepath.Join(dir, "file")
	write(t, file)
	if err := ProbeRoot(file); !errors.Is(err, ErrRootNotDir) {
		t.Fatalf("file: %v", err)
	}
	empty := filepath.Join(dir, "empty")
	mkdir(t, empty)
	if err := ProbeRoot(empty); !errors.Is(err, ErrRootEmpty) {
		t.Fatalf("empty: %v", err)
	}
	if err := ProbeRoot(dir); err != nil {
		t.Fatalf("usable: %v", err)
	}
}

func TestProbeRootUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced here")
	}
	dir := filepath.Join(t.TempDir(), "locked")
	mkdir(t, dir)
	write(t, filepath.Join(dir, "a"))
	if err := os.Chmod(dir, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	err := ProbeRoot(dir)
	if err == nil || errors.Is(err, ErrRootEmpty) || errors.Is(err, ErrRootMissing) {
		t.Fatalf("unreadable: %v", err)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	if err := ProbeRoot(filepath.Join(dir, "sub")); err == nil || errors.Is(err, ErrRootMissing) {
		t.Fatalf("unsearchable parent: %v", err)
	}
}

func write(t *testing.T, path string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestProbeRootGivesUpOnStorageThatDoesNotAnswer(t *testing.T) {
	shared := diskcall.Shared
	defer func() { diskcall.Shared = shared }()
	diskcall.Shared = diskcall.New(time.Millisecond)
	dir, release := t.TempDir(), make(chan struct{})
	defer close(release)
	_, _ = diskcall.Ask(context.Background(), diskcall.Shared, dir, func() int { <-release; return 0 })
	if err := ProbeRoot(dir); !errors.Is(err, diskcall.ErrNoAnswer) {
		t.Fatal(err)
	}
}
