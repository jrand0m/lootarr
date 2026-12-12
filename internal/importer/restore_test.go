// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func (x recycleFix) current(t *testing.T) domain.LibraryFile {
	t.Helper()
	f, ok, _ := x.e.st.Library().File(ctx, x.e.mv.m.FileID)
	if !ok {
		t.Fatal("the movie has no file")
	}
	return f
}

// newer gives the movie a newer current file at another path.
func (x recycleFix) newer(t *testing.T) string {
	t.Helper()
	p := write(t, filepath.Join(x.e.mv.m.Path, "Example Movie (2021) [Bluray-1080p].mkv"), "newer")
	f, _ := x.e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: movieRef(), Path: p, Quality: "bluray-1080p", Revision: 1})
	x.e.mv.m.FileID = f.ID
	return p
}

func TestRestorePutsTheFileBackAsCurrent(t *testing.T) {
	x := recycleFixture(t)
	logs := x.e.logTo()
	r, err := x.e.svc.Restore(ctx, x.action, false, "user")
	if err != nil || !r.Relinked || r.Path != x.old || r.Replaced != "" || len(r.Items) != 1 || r.Items[0].Title != "Example Movie" {
		t.Fatalf("restore %+v %v", r, err)
	}
	if f := x.current(t); f.Path != x.old || f.Quality != "hdtv-720p" || f.Group != "OLD" {
		t.Fatalf("current file %+v", f)
	}
	if a := x.stored(t, x.action); a.Status != "undone" {
		t.Fatalf("action %+v", a)
	}
	undone, restored := x.e.rec.Of(domain.EvRuleUndone), x.e.rec.Of(domain.EvFileRestored)
	if len(undone) != 1 || undone[0].Actor != "user" || len(restored) != 1 || restored[0].Actor != "user" ||
		restored[0].Items[0].Ref != movieRef() || restored[0].Data.(domain.FileEventData).Path != x.old {
		t.Fatalf("events undone %+v restored %+v", undone, restored)
	}
	if strings.Count(logs.String(), "file restored") != 1 || strings.Contains(logs.String(), "file adopted") {
		t.Errorf("log: %s", logs)
	}
}

func TestRestoreWithAnotherCurrentFile(t *testing.T) {
	x := recycleFixture(t)
	newer := x.newer(t)
	_, err := x.e.svc.Restore(ctx, x.action, false, "user")
	var occ OccupiedError
	if !errors.As(err, &occ) || len(occ.Paths) != 1 || occ.Paths[0] != newer || exists(x.old) || !exists(newer) {
		t.Fatalf("occupied: %v", err)
	}
	r, err := x.e.svc.Restore(ctx, x.action, true, "user")
	if err != nil || r.Replaced != newer || r.ReplacedAction == 0 || exists(newer) || !exists(x.old) || !r.Relinked {
		t.Fatalf("replace: %+v %v", r, err)
	}
	if a := x.stored(t, r.ReplacedAction); a.Evidence["cause"] != "restore" || a.Status != "acted" {
		t.Fatalf("the replaced file's recycle %+v", a)
	}
	if f := x.current(t); f.Path != x.old {
		t.Fatalf("current %+v", f)
	}
	// its undo puts the newer file back
	back, err := x.e.svc.Restore(ctx, r.ReplacedAction, true, "user")
	if err != nil || back.Replaced != x.old || x.current(t).Path != newer {
		t.Fatalf("undo of the restore: %+v %v", back, err)
	}
}

func TestRestoreOntoAnUntrackedFile(t *testing.T) {
	x := recycleFixture(t)
	write(t, x.old, "someone put this here")
	if _, err := x.e.svc.Restore(ctx, x.action, false, "user"); !errors.Is(err, ErrOccupied) {
		t.Fatalf("occupied path: %v", err)
	}
	r, err := x.e.svc.Restore(ctx, x.action, true, "user")
	if err != nil || r.Replaced != x.old || !r.Relinked {
		t.Fatalf("replace: %+v %v", r, err)
	}
	if b, _ := os.ReadFile(x.old); string(b) != "old!" {
		t.Fatalf("the restored file: %q", b)
	}
}

func TestRestoreRefusalsKeepEverything(t *testing.T) {
	x := recycleFixture(t)
	var m moveRecord
	_ = jsonUnmarshal(x.stored(t, x.action).Undo, &m)
	mode := domain.ModeShadow
	x.e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return mode }
	if _, err := x.e.svc.Restore(ctx, x.action, false, "user"); !errors.Is(err, ErrKindInactive) {
		t.Errorf("shadow: %v", err)
	}
	mode = domain.ModeActive
	if _, err := x.e.svc.Restore(ctx, 999, false, "user"); !errors.Is(err, ErrRecycleNotFound) {
		t.Errorf("unknown: %v", err)
	}
	other, _ := x.e.runner.Apply(ctx, RuleRecyclePurge, rules.Candidate{Key: m.To + ".nope"})
	if _, err := x.e.svc.Restore(ctx, other.ID, false, "user"); !errors.Is(err, ErrRecycleNotFound) {
		t.Errorf("not a recycle action: %v", err)
	}
	hidden := m.To + ".away"
	if err := os.Rename(m.To, hidden); err != nil {
		t.Fatal(err)
	}
	if _, err := x.e.svc.Restore(ctx, x.action, false, "user"); !errors.Is(err, ErrStateChanged) {
		t.Errorf("gone: %v", err)
	}
	_ = os.Rename(hidden, m.To)
	x.e.svc.d.Roots = func() []string { return []string{filepath.Join(x.e.lib, "unmounted"), x.e.lib} }
	_ = os.MkdirAll(filepath.Join(x.e.lib, "unmounted"), 0o755)
	moved := recycleInto(t, x, filepath.Join(x.e.lib, "unmounted"))
	if _, err := x.e.svc.Restore(ctx, moved, false, "user"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("unavailable root: %v", err)
	}
	if _, err := x.e.svc.Restore(ctx, x.action, false, "user"); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if _, err := x.e.svc.Restore(ctx, x.action, false, "user"); !errors.Is(err, ErrStateChanged) {
		t.Errorf("restored twice: %v", err)
	}
	if len(x.e.rec.Of(domain.EvFileRestored)) != 1 {
		t.Error("a refused restore published")
	}
}

// recycleInto recycles a file of root, then empties root so it reads as
// unmounted; it returns the recycle action.
func recycleInto(t *testing.T, x recycleFix, root string) int64 {
	t.Helper()
	p := write(t, filepath.Join(root, "f.mkv"), "f")
	a, err := x.e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: p})
	if err != nil || a.Status != "acted" {
		t.Fatalf("%+v %v", a, err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func TestRestoreOfADeletedItemsFileLeavesItUnlinked(t *testing.T) {
	x := recycleFixture(t)
	x.e.mv.m.ID = 99 // the movie is gone
	r, err := x.e.svc.Restore(ctx, x.action, false, "user")
	if err != nil || r.Relinked || !exists(x.old) || len(r.Items) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	ev := x.e.rec.Of(domain.EvFileRestored)
	if len(ev) != 1 || len(ev[0].Items) != 0 {
		t.Fatalf("file.restored %+v", ev)
	}
}

func TestTheUndoAPIRelinksWithinItsWindow(t *testing.T) {
	x := recycleFixture(t)
	if _, err := x.e.runner.Undo(ctx, x.action); err != nil {
		t.Fatal(err)
	}
	if f := x.current(t); f.Path != x.old {
		t.Fatalf("current %+v", f)
	}
	if len(x.e.rec.Of(domain.EvFileRestored)) != 1 {
		t.Fatal("file.restored")
	}
}

func TestRestoreAfterTheUndoWindow(t *testing.T) {
	x := recycleFixture(t)
	clock := time.Now().Add(31 * 24 * time.Hour)
	runner := rules.New(x.e.st.Rules(), x.e.rec, func() time.Time { return clock })
	x.e.svc.d.Rules = runner
	if err := x.e.svc.RegisterRules(runner, rules.ModeDryRun); err != nil {
		t.Fatal(err)
	}
	srv := testkit.Serve(t, func(m testkit.Mux) { runner.Mount(m); x.e.svc.Mount(m) })
	id := strconv.FormatInt(x.action, 10)
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/rules/actions/"+id+"/undo", ""); code != 409 || !strings.Contains(body, "no_undo") {
		t.Fatalf("rules undo: %d %s", code, body)
	}
	if code, body := testkit.Do(t, srv, "POST", "/api/v1/library/recycle/"+id+"/restore", `{"replace":false}`); code != 200 ||
		!strings.Contains(body, `"relinked":true`) {
		t.Fatalf("restore: %d %s", code, body)
	}
	if !exists(x.old) || x.current(t).Path != x.old {
		t.Fatal("not restored")
	}
}
