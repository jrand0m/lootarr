// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package filecheck

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var ctx = context.Background()

// memLibrary is an in-memory library: files by id and the items linked to each.
type memLibrary struct {
	mu      sync.Mutex
	files   []domain.LibraryFile
	links   map[int64][]domain.ItemRef
	listErr error
	relErr  error
	moved   map[int64]bool // records whose path changed after the listing
}

func (m *memLibrary) Files(context.Context) ([]domain.LibraryFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.files), m.listErr
}

func (m *memLibrary) Release(_ context.Context, id int64, path string) ([]domain.ItemRef, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.relErr != nil {
		return nil, false, m.relErr
	}
	if m.moved[id] {
		return nil, false, nil
	}
	i := slices.IndexFunc(m.files, func(f domain.LibraryFile) bool { return f.ID == id && f.Path == path })
	if i < 0 {
		return nil, false, nil
	}
	m.files = slices.Delete(m.files, i, i+1)
	return m.links[id], true, nil
}

func (m *memLibrary) has(id int64) bool {
	return slices.ContainsFunc(m.files, func(f domain.LibraryFile) bool { return f.ID == id })
}

type memPub struct{ events []domain.Event }

func (p *memPub) Publish(ev domain.Event) (domain.Event, error) {
	p.events = append(p.events, ev)
	return ev, nil
}

type memHealth map[domain.IntegrationRef]health.Observation

func (h memHealth) Report(ref domain.IntegrationRef, o health.Observation) domain.IntegrationHealth {
	h[ref] = o
	return domain.IntegrationHealth{Ref: ref}
}

type env struct {
	root     string
	lib      *memLibrary
	pub      *memPub
	health   memHealth
	released int
	d        Deps
}

// newEnv makes a root folder holding an unrelated file and the given media
// files (relative paths), tracked as movie files with ids 1, 2, …
func newEnv(t *testing.T, rel ...string) *env {
	t.Helper()
	root := filepath.Join(t.TempDir(), "movies")
	write(t, filepath.Join(root, "keep.nfo"))
	e := &env{root: root, lib: &memLibrary{links: map[int64][]domain.ItemRef{}}, pub: &memPub{}, health: memHealth{}}
	for i, r := range rel {
		e.track(t, int64(i+1), filepath.Join(root, r), domain.ItemRef{Kind: domain.KindMovie, ID: int64(i + 1)}, true)
	}
	e.d = Deps{Roots: func() []string { return []string{e.root} }, Files: e.lib, Pub: e.pub, Health: e.health,
		OnReleased: func(context.Context) error { e.released++; return nil }, Log: slog.New(slog.DiscardHandler)}
	return e
}

func (e *env) track(t *testing.T, id int64, path string, item domain.ItemRef, onDisk bool) {
	t.Helper()
	if onDisk {
		write(t, path)
	}
	e.lib.files = append(e.lib.files, domain.LibraryFile{ID: id, Item: item, Path: path})
	e.lib.links[id] = []domain.ItemRef{item}
}

func (e *env) rm(t *testing.T, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(e.root, rel)); err != nil {
		t.Fatal(err)
	}
}

func (e *env) checker() *Checker { return New(e.d) }

func (e *env) obs() health.Observation { return e.health[Ref(e.root)] }

func TestRunReleasesVanishedFilesOnce(t *testing.T) {
	e := newEnv(t, "A/a.mkv", "B/b.mkv", "C/c.mkv")
	e.lib.links[2] = []domain.ItemRef{{Kind: domain.KindTV, ID: 7}, {Kind: domain.KindTV, ID: 8}}
	e.lib.files[1].Item.Kind = domain.KindTV
	e.rm(t, "B/b.mkv")
	c := e.checker()
	if err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if e.lib.has(2) || !e.lib.has(1) || !e.lib.has(3) {
		t.Fatalf("files left %v", e.lib.files)
	}
	if len(e.pub.events) != 1 {
		t.Fatalf("events %v", e.pub.events)
	}
	ev := e.pub.events[0]
	data, _ := ev.Data.(domain.FileEventData)
	if ev.Type != domain.EvFileDeleted || ev.Kind != domain.KindTV || ev.Actor != "system" || len(ev.Items) != 2 ||
		ev.Items[1].Ref.ID != 8 || data.Reason != ReasonMissing || data.Path != filepath.Join(e.root, "B/b.mkv") {
		t.Fatalf("event %+v", ev)
	}
	if e.released != 1 || !e.obs().OK {
		t.Fatalf("released hook %d, health %+v", e.released, e.obs())
	}
	if err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.pub.events) != 1 || e.released != 1 {
		t.Fatalf("second run changed something: %d events, hook %d", len(e.pub.events), e.released)
	}
}

func TestRunNeverReleasesUnderAnUnavailableRoot(t *testing.T) {
	cases := []struct {
		name   string
		break_ func(t *testing.T, e *env)
		want   string
	}{
		{"missing", func(t *testing.T, e *env) { must(t, os.RemoveAll(e.root)) }, "not checked: the folder is missing"},
		{"empty mount point", func(t *testing.T, e *env) { must(t, os.RemoveAll(e.root)); mkdir(t, e.root) },
			"not checked: " + ErrRootEmpty.Error()},
		{"not a directory", func(t *testing.T, e *env) { must(t, os.RemoveAll(e.root)); write(t, e.root) },
			"not checked: the path is not a directory"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t, "A/a.mkv", "B/b.mkv")
			c.break_(t, e)
			rep, err := e.checker().Folder(ctx, "")
			must(t, err)
			if err := e.checker().Run(ctx); err != nil {
				t.Fatal(err)
			}
			if len(e.lib.files) != 2 || len(e.pub.events) != 0 || e.released != 0 {
				t.Fatalf("released under an unavailable root: %v", e.lib.files)
			}
			cnt := rep.Roots[e.root]
			if cnt.Unchecked != 2 || cnt.Missing != 0 || cnt.Released != 0 || e.obs().Message != c.want || e.obs().OK {
				t.Fatalf("count %+v health %+v", cnt, e.obs())
			}
		})
	}
}

func TestRunKeepsFilesTheSystemCannotStat(t *testing.T) {
	e := newEnv(t, "A/a.mkv", "B/b.mkv")
	e.d.Stat = func(string) error { return &fs.PathError{Op: "stat", Err: syscall.EACCES} }
	rep, err := e.checker().Folder(ctx, e.root)
	must(t, err)
	if len(e.lib.files) != 2 || rep.Roots[e.root].Unchecked != 2 {
		t.Fatalf("files %v report %+v", e.lib.files, rep)
	}
}

func TestRootLostMidCheckReleasesNothing(t *testing.T) {
	e := newEnv(t, "A/a.mkv", "B/b.mkv")
	e.rm(t, "A/a.mkv")
	calls := 0
	e.d.Probe = func(string) error {
		calls++
		if calls > 1 {
			return errors.New("stale file handle")
		}
		return nil
	}
	rep, err := e.checker().Folder(ctx, "")
	must(t, err)
	cnt := rep.Roots[e.root]
	if len(e.lib.files) != 2 || cnt.Unavailable != "stale file handle" || cnt.Missing != 0 || cnt.Unchecked != 2 {
		t.Fatalf("files %v count %+v", e.lib.files, cnt)
	}
}

func TestRootLostAfterACleanCheckIsNotReported(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	calls := 0
	e.d.Probe = func(string) error {
		calls++
		if calls > 1 {
			return errors.New("stale file handle")
		}
		return nil
	}
	rep, err := e.checker().Folder(ctx, "")
	must(t, err)
	if cnt := rep.Roots[e.root]; cnt.Unavailable != "" || cnt.Unchecked != 0 || calls != 1 {
		t.Fatalf("count %+v probes %d", cnt, calls)
	}
}

func TestAMovedRecordIsNotReleased(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	e.rm(t, "A/a.mkv")
	e.lib.moved = map[int64]bool{1: true}
	rep, err := e.checker().Folder(ctx, "")
	must(t, err)
	if len(e.pub.events) != 0 || rep.Released() != 0 || e.released != 0 {
		t.Fatalf("events %v report %+v", e.pub.events, rep)
	}
}

func TestIndexRebuildErrorsAreReturned(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	e.rm(t, "A/a.mkv")
	e.d.OnReleased = func(context.Context) error { return errors.New("index") }
	if err := e.checker().Run(ctx); err == nil || e.lib.has(1) {
		t.Fatalf("err %v", err)
	}
}

func TestAFileThatReappearsIsKept(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	seen := 0
	e.d.Stat = func(string) error {
		seen++
		if seen == 1 {
			return fs.ErrNotExist
		}
		return nil
	}
	rep, err := e.checker().Folder(ctx, "")
	must(t, err)
	if !e.lib.has(1) || rep.Roots[e.root].Missing != 1 || rep.Roots[e.root].Released != 0 || e.released != 0 {
		t.Fatalf("report %+v", rep)
	}
}

func TestOnlyActiveKindsInsideRootsAreChecked(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	e.track(t, 2, filepath.Join(e.root, "Show/s.mkv"), domain.ItemRef{Kind: domain.KindTV, ID: 2}, false)
	e.track(t, 3, filepath.Join(filepath.Dir(e.root), "elsewhere/x.mkv"), domain.ItemRef{Kind: domain.KindMovie, ID: 3}, false)
	e.d.Active = func(k domain.MediaKind) bool { return k == domain.KindMovie }
	rep, err := e.checker().Folder(ctx, "")
	must(t, err)
	if !e.lib.has(2) || !e.lib.has(3) || rep.Outside != 1 || rep.Roots[e.root].Tracked != 1 {
		t.Fatalf("files %v report %+v", e.lib.files, rep)
	}
}

func TestFolderChecksOnlyThatFolderAndLeavesHealth(t *testing.T) {
	e := newEnv(t, "A/a.mkv", "B/b.mkv")
	e.rm(t, "A/a.mkv")
	e.rm(t, "B/b.mkv")
	rep, err := e.checker().Folder(ctx, filepath.Join(e.root, "A"))
	must(t, err)
	if e.lib.has(1) || !e.lib.has(2) || rep.Released() != 1 || len(e.health) != 0 {
		t.Fatalf("files %v report %+v health %v", e.lib.files, rep, e.health)
	}
}

func TestMassLossIsReleasedAndReported(t *testing.T) {
	var rel []string
	for _, n := range "abcdefghijkl" {
		rel = append(rel, string(n)+".mkv")
	}
	e := newEnv(t, rel...)
	for _, r := range rel[:11] {
		e.rm(t, r)
	}
	must(t, e.checker().Run(ctx))
	if len(e.lib.files) != 1 || e.obs().Message != "11 of 12 tracked files were missing; their items are wanted again" {
		t.Fatalf("files %v health %+v", e.lib.files, e.obs())
	}
	must(t, e.checker().Run(ctx))
	if !e.obs().OK {
		t.Fatalf("health after a quiet check %+v", e.obs())
	}
}

func TestAnUnlinkedRecordNamesItsOwnItem(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	e.lib.links[1] = nil
	e.rm(t, "A/a.mkv")
	must(t, e.checker().Run(ctx))
	if len(e.pub.events) != 1 || e.pub.events[0].Items[0].Ref != (domain.ItemRef{Kind: domain.KindMovie, ID: 1}) {
		t.Fatalf("events %+v", e.pub.events)
	}
}

func TestStoreErrorsAreReturned(t *testing.T) {
	e := newEnv(t, "A/a.mkv", "B/b.mkv")
	e.rm(t, "A/a.mkv")
	e.rm(t, "B/b.mkv")
	e.lib.relErr = errors.New("disk I/O error")
	if err := e.checker().Run(ctx); err == nil || len(e.pub.events) != 0 || e.released != 0 {
		t.Fatalf("err %v events %d", err, len(e.pub.events))
	}
	e.lib.listErr, e.lib.relErr = errors.New("locked"), nil
	if _, err := e.checker().Folder(ctx, ""); err == nil || len(e.health) != 0 {
		t.Fatalf("list error %v", err)
	}
}

func TestNewFillsDefaults(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	e.rm(t, "A/a.mkv")
	c := New(Deps{Roots: e.d.Roots, Files: e.lib, Pub: e.pub, Health: e.health})
	must(t, c.Run(ctx))
	if e.lib.has(1) || !e.obs().OK {
		t.Fatalf("defaults: files %v health %+v", e.lib.files, e.obs())
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAnUnavailableRootIsReportedEvenWhenItsFilesStat(t *testing.T) {
	e := newEnv(t, "A/a.mkv")
	e.d.Probe = func(string) error { return errors.New("permission denied") }
	rep, err := e.checker().Folder(ctx, "")
	must(t, err)
	if cnt := rep.Roots[e.root]; cnt.Unavailable != "permission denied" || cnt.Unchecked != 1 {
		t.Fatalf("count %+v", cnt)
	}
}

func TestARootWithoutTrackedFilesIsNotProbed(t *testing.T) {
	e := newEnv(t)
	gone := filepath.Join(e.root, "..", "never-created")
	e.d.Roots = func() []string { return []string{e.root, gone} }
	must(t, e.checker().Run(ctx))
	if o := e.health[Ref(gone)]; !o.OK {
		t.Fatalf("an empty root is fine: %+v", o)
	}
}

func TestFilesAreNotJudgedWhileTheirStorageIsAway(t *testing.T) {
	e := newEnv(t, "A/a.mkv", "B/b.mkv")
	e.rm(t, "B/b.mkv")
	gone := true
	e.d.Storage = testkit.TakeAway(&gone, e.root)
	probed := 0
	e.d.Probe = func(root string) error { probed++; return ProbeRoot(root) }
	c := e.checker()
	if err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if probed != 0 || len(e.health) != 0 || !e.lib.has(2) {
		t.Fatalf("probed %d, health %v, files %v", probed, e.health, e.lib.files)
	}
	c.mu.Lock() // a check stuck on that storage
	_, err := c.Folder(ctx, e.root)
	c.mu.Unlock()
	if !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(err)
	}
	gone = false
	if err := c.Run(ctx); err != nil || e.lib.has(2) || !e.obs().OK {
		t.Fatal("judged once the storage is back", err, e.obs())
	}
}
