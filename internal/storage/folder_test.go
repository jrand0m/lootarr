// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
)

var t0 = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)

func pathErr(err error) error { return &fs.PathError{Op: "stat", Path: "/movies", Err: err} }

func TestJudge(t *testing.T) {
	seen := Folder{Path: "/movies", Mount: "/movies"}
	for name, tc := range map[string]struct {
		known    Folder
		r        Reading
		expected int
		want     Finding
		reason   string
	}{
		"as before":                      {seen, Reading{Mount: "/movies"}, 0, Good, ""},
		"files found":                    {seen, Reading{Mount: "/movies", Found: 1}, 3, Good, ""},
		"empty new library":              {Folder{}, Reading{Mount: "/", Empty: true}, 0, Good, ""},
		"a file on record is found":      {seen, Reading{Mount: "/", Found: 1}, 3, Good, ""},
		"empty with files on record":     {seen, Reading{Mount: "/movies", Empty: true}, 1, Gone, "is empty, although lootarr has files on record there"},
		"files removed by hand":          {seen, Reading{Mount: "/movies"}, 3, Good, ""},
		"mount lost":                     {seen, Reading{Mount: "/", Empty: true}, 0, Gone, "is not mounted: the disk usually at /movies is not there"},
		"mount lost, other files":        {seen, Reading{Mount: "/"}, 3, Gone, "is not mounted: the disk usually at /movies is not there"},
		"moved to the parent disk":       {seen, Reading{Mount: "/", Found: 2}, 3, Good, ""},
		"marked by the user":             {seen, Reading{Mount: "/", Empty: true, Marker: true}, 3, Good, ""},
		"a disk mounted on a plain path": {Folder{Mount: "/"}, Reading{Mount: "/movies"}, 0, Good, ""},
		"missing":                        {seen, Reading{Err: pathErr(syscall.ENOENT)}, 0, Gone, "is missing"},
		"missing, only files known":      {Folder{}, Reading{Err: pathErr(syscall.ENOENT)}, 1, Gone, "is missing"},
		"a file in its place":            {seen, Reading{Err: diskcall.ErrNotDir}, 0, Gone, "is missing"},
		"never seen":                     {Folder{}, Reading{Err: pathErr(syscall.ENOENT)}, 0, Unknown, ""},
		"missing after no answer":        {Folder{Phase: Away}, Reading{Err: pathErr(syscall.ENOENT)}, 0, Gone, "is missing"},
		"stale handle":                   {seen, Reading{Err: pathErr(syscall.ESTALE)}, 0, Doubt, "cannot be read (" + syscall.ESTALE.Error() + ")"},
		"I/O error":                      {seen, Reading{Err: syscall.EIO}, 0, Doubt, "cannot be read (" + syscall.EIO.Error() + ")"},
		"no answer":                      {Folder{}, Reading{Err: diskcall.ErrNoAnswer}, 0, Doubt, "does not answer"},
		"no access":                      {seen, Reading{Err: pathErr(syscall.EACCES)}, 5, Good, ""},
	} {
		if got, reason := Judge(tc.known, tc.r, tc.expected); got != tc.want || reason != tc.reason {
			t.Errorf("%s: %s %q", name, got, reason)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, tc := range []struct {
		dir, path string
		want      bool
	}{{"/movies", "/movies", true}, {"/movies/", "/movies/a/b", true}, {"/movies", "/movies-4k/a", false},
		{"/", "/movies", true}, {"/movies/a", "/movies", false}} {
		if got := Within(tc.dir, tc.path); got != tc.want {
			t.Errorf("Within(%s, %s) = %v", tc.dir, tc.path, got)
		}
	}
}

// step is one finding at a time after t0 and the phase it must lead to.
type step struct {
	at    time.Duration
	what  Finding
	phase Phase
}

func walk(t *testing.T, f Folder, steps ...step) Folder {
	t.Helper()
	for i, s := range steps {
		if f = Next(f, s.what, "r", t0.Add(s.at)); f.Phase != s.phase {
			t.Fatalf("step %d: %s after %v gives %s, want %s", i, s.what, s.at, f.Phase, s.phase)
		}
	}
	return f
}

func TestOneBadCheckHoldsWorkASecondPauses(t *testing.T) {
	f := walk(t, Folder{Path: "/m", Mount: "/m"}, step{0, Good, Ready}, step{30 * time.Second, Doubt, Doubtful})
	if !f.Waiting() || f.Lost() || f.Reason != "r" || !f.Since.Equal(t0.Add(30*time.Second)) {
		t.Fatalf("%+v", f)
	}
	walk(t, f, step{31 * time.Second, Doubt, Doubtful}, step{45*time.Second - 1, Doubt, Doubtful}, step{45 * time.Second, Doubt, Away})
	f = walk(t, f, step{40 * time.Second, Good, Ready})
	if f.Waiting() || f.Reason != "" || !f.Since.IsZero() || !f.ReturnedAt.IsZero() {
		t.Fatalf("a hiccup leaves no trace: %+v", f)
	}
	walk(t, f, step{41 * time.Second, Gone, Away})
	f = walk(t, f, step{50 * time.Second, Doubt, Doubtful}, step{51 * time.Second, Gone, Away})
	if !f.Lost() || !f.Since.Equal(t0.Add(50*time.Second)) {
		t.Fatalf("%+v", f)
	}
}

func TestAFolderIsBackAfterTheHoldOff(t *testing.T) {
	f := walk(t, Folder{Phase: Ready}, step{0, Gone, Away}, step{time.Hour, Good, Returning})
	if !f.Lost() || !f.Waiting() {
		t.Fatal("a returning folder still waits")
	}
	f = walk(t, f, step{time.Hour + HoldOff - 1, Good, Returning}, step{time.Hour + HoldOff, Good, Ready})
	if !f.ReturnedAt.Equal(t0.Add(time.Hour+HoldOff)) || f.Lost() || !f.GoodSince.IsZero() {
		t.Fatalf("%+v", f)
	}
}

func TestALossDuringTheHoldOffStartsItOver(t *testing.T) {
	walk(t, Folder{}, step{0, Gone, Away}, step{time.Minute, Good, Returning}, step{2 * time.Minute, Doubt, Away},
		step{3 * time.Minute, Good, Returning}, step{5*time.Minute - 1, Good, Returning}, step{5 * time.Minute, Good, Ready})
}

func TestAFolderThatComesAndGoesWaitsLonger(t *testing.T) {
	f := Folder{}
	at := time.Duration(0)
	for i, want := range []time.Duration{2, 4, 8, 16, 30, 30} {
		f = walk(t, f, step{at, Gone, Away}, step{at, Good, Returning},
			step{at + want*time.Minute - 1, Good, Returning}, step{at + want*time.Minute, Good, Ready})
		if f.Flaps != i {
			t.Fatalf("flaps %d, want %d", f.Flaps, i)
		}
		at += want*time.Minute + FlapWindow
	}
	f = walk(t, f, step{at + 1, Gone, Away})
	if f.Flaps != 0 {
		t.Fatalf("a quiet hour forgets the flaps: %+v", f)
	}
	if holdOff(5000) != MaxHoldOff {
		t.Fatal("the hold-off is capped")
	}
}

func TestAFolderThatWasNeverThereIsNotWaitedFor(t *testing.T) {
	f := Next(Folder{Path: "/x", Clients: nil, Phase: Doubtful, Reason: "r"}, Unknown, "", t0)
	if f.Waiting() || f.Path != "/x" || f.Reason != "" {
		t.Fatalf("%+v", f)
	}
}

func TestARestartStartsTheHoldOffOver(t *testing.T) {
	if f := (Folder{Phase: Returning, GoodSince: t0}).Restarted(); f.Phase != Away || !f.GoodSince.IsZero() {
		t.Fatalf("%+v", f)
	}
	for _, p := range []Phase{Ready, Doubtful, Away} {
		if f := (Folder{Phase: p}).Restarted(); f.Phase != p {
			t.Fatalf("%s became %s", p, f.Phase)
		}
	}
}

func TestReadAFolder(t *testing.T) {
	dir := t.TempDir()
	if r := Read(dir, nil); r.Err != nil || !r.Empty || r.Marker || r.Mount == "" || !Within(r.Mount, realPath(t, dir)) {
		t.Fatalf("%+v", r)
	}
	for i := range 40 { // more than one batch of names
		mkdir(t, dir, ownPrefix+string(rune('a'+i)))
	}
	if r := Read(dir, nil); !r.Empty {
		t.Fatal("lootarr's own folders do not count")
	}
	film := filepath.Join(dir, "film")
	mkdir(t, dir, "film")
	if r := Read(dir, []string{film, filepath.Join(dir, "gone")}); r.Empty || r.Found != 1 {
		t.Fatalf("%+v", r)
	}
	mkdir(t, dir, Marker)
	if r := Read(dir, nil); !r.Marker {
		t.Fatal("marker")
	}
	if r := Read(filepath.Join(dir, "none"), nil); !errors.Is(r.Err, fs.ErrNotExist) {
		t.Fatal(r.Err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := Read(file, nil); !errors.Is(r.Err, diskcall.ErrNotDir) {
		t.Fatal(r.Err)
	}
}

func mkdir(t *testing.T, parts ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(parts...), 0o755); err != nil {
		t.Fatal(err)
	}
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func TestMountPoint(t *testing.T) {
	if got := mountPoint("/"); got != "/" {
		t.Fatal(got)
	}
	if got := mountPoint("/dev"); got != "/dev" { // its own file system on Linux and macOS
		t.Fatal(got)
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/dev", link); err != nil {
		t.Fatal(err)
	}
	if got := mountPoint(link); got != "/dev" {
		t.Fatalf("a link is on the disk it leads to: %s", got)
	}
	sub := filepath.Join(realPath(t, dir), "sub")
	mkdir(t, sub)
	if got := mountPoint(sub); got == sub || got != mountPoint(dir) {
		t.Fatalf("a folder is on its parent's disk: %s", got)
	}
	if got := mountPoint(filepath.Join(sub, "none")); got != "" {
		t.Fatal(got)
	}
}
