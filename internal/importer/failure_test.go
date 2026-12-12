// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/rules"
)

func TestPlaceErrorsAreNamedByTheirCause(t *testing.T) {
	pathErr := func(e error) error { return &fs.PathError{Op: "open", Path: "/lib/x.partial", Err: e} }
	cases := []struct {
		err  error
		want string
	}{
		{fmt.Errorf("check: %w", ErrNoSpace), CodeNoSpace},
		{fmt.Errorf("copy of x: %w", pathErr(syscall.ENOSPC)), CodeNoSpace},
		{pathErr(syscall.EDQUOT), CodeNoSpace},
		{errConflict, CodeConflict},
		{fmt.Errorf("copy of x: %w", pathErr(syscall.EACCES)), CodePermission},
		{pathErr(syscall.EPERM), CodePermission},
		{pathErr(syscall.EROFS), CodePermission},
		{pathErr(syscall.ENOENT), CodePathNotFound},
		{fmt.Errorf("recycling x: %w", errNotRecycled), CodeRecycleFailed},
		{recordError(errors.New("database is locked")), CodeRecordFailed},
		{errors.New("input/output error"), CodePlaceFailed},
	}
	for _, c := range cases {
		if got := placeCode(c.err); got != c.want {
			t.Errorf("%v: %s, want %s", c.err, got, c.want)
		}
	}
	if !rootProblem(CodeNoSpace) || !rootProblem(CodePermission) || rootProblem(CodeConflict) || rootProblem(CodeRecordFailed) {
		t.Fatal("only no space and no write access are root folder problems")
	}
}

// A library folder lootarr may not write to blocks the import (a retry
// imports it once fixed) and tells the root folder's check.
func TestUnwritableLibraryBlocksTheImport(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a user other than root")
	}
	e := newEnv(t)
	var told []string
	e.svc.d.RootProblem = func(root string) { told = append(told, root) }
	e.mv.m.RootFolder = e.lib
	if err := os.MkdirAll(e.lib, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(e.lib, 0o755) })
	e.payload(t, map[string]string{"movie.mkv": "x"})
	e.completed(t, 7)
	o := e.q.outcomes[0]
	if o.Status != domain.ImportBlocked || o.ReasonCode != CodePermission || !strings.Contains(o.Items[0].Reason, "permission denied") {
		t.Fatalf("%+v", o)
	}
	if len(told) != 1 || told[0] != e.lib || len(e.rec.Of(domain.EvImportFailed)) != 0 {
		t.Fatalf("root folder told %v; failed events %d", told, len(e.rec.Of(domain.EvImportFailed)))
	}
}

// failingLibrary fails to save library records.
type failingLibrary struct{ Library }

func (failingLibrary) SaveFile(context.Context, domain.LibraryFile) (domain.LibraryFile, error) {
	return domain.LibraryFile{}, errors.New("database is locked")
}

func TestLibraryWriteErrorBlocksTheImport(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Library = failingLibrary{e.st.Library()}
	e.payload(t, map[string]string{"movie.mkv": "x"})
	e.completed(t, 7)
	if o := e.q.outcomes[0]; o.Status != domain.ImportBlocked || o.ReasonCode != CodeRecordFailed || !strings.Contains(o.Items[0].Reason, "locked") {
		t.Fatalf("%+v", o)
	}
}

// upgradeEnv imports an old file, then readies a better release.
func upgradeEnv(t *testing.T) (*env, string, *health.Registry) {
	t.Helper()
	e := newEnv(t)
	reg := health.New(nil, nil, nil)
	e.svc.d.Health = reg
	e.payload(t, map[string]string{"movie.mkv": "old"})
	e.q.title = "Example.Movie.2021.720p.HDTV.x264-OLD"
	e.completed(t, 7)
	old := e.q.outcomes[0].Items[0].NewPaths[0]
	e.q.d.Title, e.q.title = "Example.Movie.2021.1080p.BluRay.x264-NEW", "Example.Movie.2021.1080p.BluRay.x264-NEW"
	e.payload(t, map[string]string{"movie.mkv": "new and better"})
	return e, old, reg
}

func (e *env) recycleHealth(reg *health.Registry) domain.IntegrationHealth {
	h, _ := reg.Get(domain.IntegrationRef{Type: RecycleHealthType, Key: domain.ObjectKey(e.svc.recycleDir())})
	return h
}

// The replaced file is recycled after the new one is in place: when the
// recycling rule is off the upgrade still counts, the old file stays and
// Health says why; the next recycle that works clears it.
func TestUpgradeStandsWhenTheRecycleRuleIsOff(t *testing.T) {
	e, old, reg := upgradeEnv(t)
	e.runner.SetModes(map[string]rules.Mode{RuleUpgradeReplace: rules.ModeOff})
	e.completed(t, 8)
	o := e.q.outcomes[1]
	if o.Status != domain.ImportImported || o.Items[0].Outcome != "upgraded" || len(o.Items[0].ReplacedPaths) != 0 {
		t.Fatalf("%+v", o)
	}
	if !exists(old) || !exists(o.Items[0].NewPaths[0]) || len(e.rec.Of(domain.EvImportFailed)) != 0 {
		t.Fatal("both files stay and nothing failed")
	}
	h := e.recycleHealth(reg)
	if h.Status != domain.HealthDegraded || h.LastErrorClass != health.ClassConfig || !strings.HasPrefix(h.LastErrorMessage, "recycle failed: recycling "+old) {
		t.Fatalf("health %+v", h)
	}
	e.runner.SetModes(map[string]rules.Mode{RuleUpgradeReplace: rules.ModeLive})
	f, _, _ := e.st.Library().File(ctx, 1) // the old file keeps its record
	if err := e.svc.replace(ctx, f); err != nil || exists(old) {
		t.Fatal("recycled once the rule is live", err)
	}
	if h := e.recycleHealth(reg); h.Status != domain.HealthOK {
		t.Fatalf("cleared: %+v", h)
	}
}

// With no root folder and no cross-filesystem rename, a recycle that would
// not fit the data folder stops before copying; the upgrade still counts.
func TestRecycleCopyChecksFreeSpace(t *testing.T) {
	e, old, reg := upgradeEnv(t)
	rename = func(string, string) error { return &os.LinkError{Op: "rename", Err: syscall.EXDEV} }
	defer func() { rename = os.Rename }()
	e.svc.d.FreeSpace = func(p string) int64 {
		if strings.HasPrefix(p, e.data) {
			return 0
		}
		return 1 << 40
	}
	e.completed(t, 8)
	if o := e.q.outcomes[1]; o.Status != domain.ImportImported || o.Items[0].Outcome != "upgraded" {
		t.Fatalf("%+v", o)
	}
	if !exists(old) {
		t.Fatal("the old file stays")
	}
	if h := e.recycleHealth(reg); h.LastErrorClass != health.ClassDiskFull || !strings.Contains(h.LastErrorMessage, "not enough free space") {
		t.Fatalf("health %+v", h)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.data, "recycle")); len(entries) != 0 {
		t.Fatalf("no partial copy left: %v", entries)
	}
}

// When the new file takes the old one's name, the old one must be recycled
// first; if it cannot be, the import is blocked and nothing is lost.
func TestSameNameUpgradeBlocksWhenTheOldFileCannotBeRecycled(t *testing.T) {
	e := newEnv(t)
	sch := naming.Scheme{Rename: false}.Or(naming.DefaultMovie())
	e.svc.d.Naming = func(domain.MediaKind) naming.Scheme { return sch }
	e.payload(t, map[string]string{"movie.mkv": "old"})
	e.q.title = "Example.Movie.2021.720p.HDTV.x264-OLD"
	e.completed(t, 7)
	old := e.q.outcomes[0].Items[0].NewPaths[0]
	e.q.d.Title, e.q.title = "Example.Movie.2021.1080p.BluRay.x264-NEW", "Example.Movie.2021.1080p.BluRay.x264-NEW"
	e.payload(t, map[string]string{"movie.mkv": "new and better"})
	e.runner.SetModes(map[string]rules.Mode{RuleUpgradeReplace: rules.ModeDryRun})
	e.completed(t, 8)
	if o := e.q.outcomes[1]; o.Status != domain.ImportBlocked || o.ReasonCode != CodeRecycleFailed {
		t.Fatalf("%+v", o)
	}
	if b, _ := os.ReadFile(old); string(b) != "old" {
		t.Fatal("the old file is untouched")
	}
}

// A replaced file is recycled into the hidden folder of its root folder, a
// rename on the library's own file system; undo and the purge work on it,
// and the purge still clears files recycled into the data folder before.
func TestRecycleStaysOnTheRootFolder(t *testing.T) {
	e, old, _ := upgradeEnv(t)
	legacy := write(t, filepath.Join(e.lib, "Other", "other.mkv"), "y")
	if _, err := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: legacy}); err != nil || exists(legacy) {
		t.Fatal("recycled into the data folder without root folders", err)
	}
	e.svc.d.Roots = func() []string { return []string{"/elsewhere", e.lib} }
	e.completed(t, 8)
	if o := e.q.outcomes[1]; o.Items[0].Outcome != "upgraded" || o.Items[0].ReplacedPaths[0] != old {
		t.Fatalf("%+v", o)
	}
	found := recycled(filepath.Join(e.lib, RecycleFolder), filepath.Base(old))
	if len(found) != 1 || exists(old) {
		t.Fatalf("recycled into the root folder: %v", found)
	}
	acts, _, _ := e.runner.Actions(ctx, 0, 10)
	if _, err := e.svc.Restore(ctx, acts[0].ID, true, "user"); err != nil || !exists(old) || exists(found[0]) {
		t.Fatal("restore puts it back", err)
	}
	if _, err := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: old}); err != nil || exists(old) {
		t.Fatal("recycled again", err)
	}
	e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + time.Hour) }
	if counts, err := e.runner.Run(ctx, RuleRecyclePurge); err != nil || counts[rules.ClassActed] != 3 {
		t.Fatal("both areas purged", counts, err)
	}
	for _, area := range []string{filepath.Join(e.lib, RecycleFolder), filepath.Join(e.data, "recycle")} {
		if entries, _ := os.ReadDir(area); len(entries) != 0 {
			t.Fatalf("%s not purged: %v", area, entries)
		}
	}
	if !junk(RecycleFolder) {
		t.Fatal("payload scans skip the recycle folder")
	}
}

// A file the rename cannot move (a root folder spanning file systems) goes
// to the data folder's area.
func TestRecycleFallsBackToTheDataFolder(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Roots = func() []string { return []string{e.lib} }
	path := write(t, filepath.Join(e.lib, "Movie", "movie.mkv"), "x")
	calls := 0
	rename = func(from, to string) error {
		calls++
		if calls == 1 {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
		}
		return os.Rename(from, to)
	}
	defer func() { rename = os.Rename }()
	if _, err := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: path}); err != nil || exists(path) {
		t.Fatal(err)
	}
	if found := recycled(filepath.Join(e.data, "recycle"), "movie.mkv"); len(found) != 1 {
		t.Fatal("recycled into the data folder")
	}
	if entries, _ := os.ReadDir(filepath.Join(e.lib, RecycleFolder)); len(entries) != 0 {
		t.Fatalf("no empty entry left in the root folder: %v", entries)
	}
}

// recycled lists the entries named name in a recycle area.
func recycled(area, name string) []string {
	var out []string
	entries, _ := os.ReadDir(area)
	for _, en := range entries {
		if p := filepath.Join(area, en.Name(), name); exists(p) {
			out = append(out, p)
		}
	}
	return out
}

// Each root folder has its own recycle area on Health; files outside every
// root folder share the data folder's. An area that never failed has no record.
func TestRecycleHealthPerArea(t *testing.T) {
	e := newEnv(t)
	reg := health.New(nil, nil, nil)
	e.svc.d.Health = reg
	e.svc.d.Roots = func() []string { return []string{e.lib} }
	inside, outside := filepath.Join(e.lib, "M", "m.mkv"), filepath.Join(e.dl, "x.mkv")
	if r := e.svc.recycleRef(inside); r.Key != domain.ObjectKey(e.lib) || r.Type != RecycleHealthType {
		t.Fatalf("%+v", r)
	}
	if r := e.svc.recycleRef(outside); r.Key != domain.ObjectKey(e.svc.recycleDir()) {
		t.Fatalf("%+v", r)
	}
	e.svc.reportRecycle(inside, nil)
	if len(reg.List()) != 0 {
		t.Fatal("no record for an area that never failed")
	}
	e.svc.reportRecycle(inside, &fs.PathError{Op: "rename", Path: inside, Err: syscall.EACCES})
	if h, _ := reg.Get(e.svc.recycleRef(inside)); h.LastErrorClass != health.ClassPath || !strings.Contains(h.LastErrorMessage, "permission denied") {
		t.Fatalf("%+v", h)
	}
}
