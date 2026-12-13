// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type fakeHealth struct {
	mu    sync.Mutex
	ok    int
	class string
	msg   string
}

func (h *fakeHealth) OK(domain.IntegrationRef) {
	h.mu.Lock()
	h.ok++
	h.class, h.msg = "", ""
	h.mu.Unlock()
}
func (h *fakeHealth) Fail(_ domain.IntegrationRef, class, msg string) {
	h.mu.Lock()
	h.class, h.msg = class, msg
	h.mu.Unlock()
}

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *logBuf) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// clock advances a second on every reading.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Second)
	return c.t
}

type rig struct {
	svc    *Service
	st     *store.Store
	dir    string
	bus    *testkit.Recorder
	health *fakeHealth
	logs   *logBuf
	clock  *clock
	free   int64
}

func newRig(t *testing.T, opts ...func(*Options)) *rig {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	_ = st.Settings().Set(context.Background(), "k", "v")
	r := &rig{st: st, dir: dir, bus: &testkit.Recorder{}, health: &fakeHealth{}, logs: &logBuf{}, clock: &clock{t: at}, free: 1 << 40}
	o := Options{DataDir: dir, Snapshot: st.Snapshot, Bus: r.bus, Health: r.health, Log: slog.New(slog.NewJSONHandler(r.logs, nil)),
		Version: "0.17.0", FreeSpace: func(string) int64 { return r.free }, Now: r.clock.Now, Every: time.Nanosecond, Keep: 4}
	for _, f := range opts {
		f(&o)
	}
	r.svc = New(o)
	return r
}

func TestBackUpNow(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	a, err := r.svc.Run(ctx, Manual, ByUser)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := r.svc.List(ctx)
	if len(list) != 1 || !a.Restorable || list[0].Name != a.Name || list[0].Kind != Manual || !list[0].Restorable || list[0].LootarrVersion != "0.17.0" ||
		list[0].SchemaVersion == 0 || list[0].SizeBytes != a.SizeBytes || !strings.HasSuffix(a.Name, "-manual.tar.gz") {
		t.Fatalf("%+v / %+v", list, a)
	}
	if _, err := Extract(filepath.Join(r.svc.Dir(), a.Name), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	cmds := r.bus.Of(domain.EvCommandUpdated)
	if len(cmds) < 3 {
		t.Fatalf("%d command updates", len(cmds))
	}
	for _, c := range cmds[:len(cmds)-1] {
		cs := c.Data.(domain.CommandState)
		if cs.State != domain.CommandRunning || cs.Progress > 99 || cs.FinishedAt != nil {
			t.Fatalf("%+v", cs)
		}
	}
	last := cmds[len(cmds)-1].Data.(domain.CommandState)
	if last.State != domain.CommandCompleted || last.Progress != 100 || last.FinishedAt == nil || last.Result.(map[string]any)["file"] != a.Name {
		t.Fatalf("%+v", last)
	}
	done := r.bus.Of(domain.EvBackupCompleted)
	data := done[0].Data.(domain.BackupEventData)
	if len(done) != 1 || done[0].Actor != "user" || data.File != a.Name || data.SizeBytes != a.SizeBytes || data.Kind != "manual" || data.Reason != "manual" {
		t.Fatalf("%+v", done)
	}
	if r.health.ok != 1 || !strings.Contains(r.logs.String(), `"msg":"backup written"`) {
		t.Fatal("health or log")
	}
	if left, _ := os.ReadDir(r.svc.Dir()); len(left) != 1 {
		t.Fatalf("leftovers: %v", left)
	}
	if c := r.svc.Command(); c == nil || c.State != domain.CommandCompleted {
		t.Fatal("finished command not kept")
	}
	r.clock.t = r.clock.t.Add(CommandKept)
	if r.svc.Command() != nil {
		t.Fatal("command kept too long")
	}
}

func TestOneBackupAtATime(t *testing.T) {
	block := make(chan struct{})
	r := newRig(t, func(o *Options) {
		snap := o.Snapshot
		o.Snapshot = func(ctx context.Context, dst string) error { <-block; return snap(ctx, dst) }
	})
	c, err := r.svc.Start(Manual, ByUser)
	if err != nil || c.State != domain.CommandRunning || c.Name != "backup" || len(c.ID) != 12 {
		t.Fatalf("%+v %v", c, err)
	}
	if running := r.svc.Command(); running == nil || running.State != domain.CommandRunning {
		t.Fatal("running command not shown")
	}
	if _, err := r.svc.Start(Manual, ByUser); !errors.Is(err, ErrRunning) {
		t.Fatal(err)
	}
	if err := r.svc.Scheduled(context.Background()); err != nil || !strings.Contains(r.logs.String(), "scheduled backup skipped: a backup is running") {
		t.Fatalf("scheduled run beside a manual one: %v", err)
	}
	close(block)
	testkit.Eventually(t, 5*time.Second, "backup done", func() bool { return len(r.bus.Of(domain.EvBackupCompleted)) == 1 })
	if _, err := r.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatal("a finished backup blocks the next")
	}
}

func TestNotEnoughSpace(t *testing.T) {
	r := newRig(t)
	r.free = databaseBytes(r.dir) // below 1.1 ×
	_, err := r.svc.Run(context.Background(), Manual, ByUser)
	if !errors.Is(err, ErrInsufficientSpace) {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(r.svc.Dir()); len(entries) != 0 {
		t.Fatal("something was written")
	}
	if r.health.class != "disk_full" || !strings.Contains(r.health.msg, "bytes free") {
		t.Fatalf("%+v", r.health)
	}
	failed := r.bus.Of(domain.EvBackupFailed)
	if len(failed) != 1 || failed[0].Data.(domain.BackupEventData).Error == "" || failed[0].Data.(domain.BackupEventData).Kind != "manual" {
		t.Fatalf("%+v", failed)
	}
	if c := r.svc.Command(); c.State != domain.CommandFailed || c.Message == "" {
		t.Fatalf("%+v", c)
	}
	r.free = databaseBytes(r.dir) * 11 / 10 // exactly enough
	if _, err := r.svc.Run(context.Background(), Manual, ByUser); err != nil {
		t.Fatalf("enough space refused: %v", err)
	}
	if r.health.class != "" {
		t.Fatal("health not back to OK")
	}
}

func TestASnapshotErrorLeavesNothing(t *testing.T) {
	r := newRig(t, func(o *Options) {
		o.Snapshot = func(_ context.Context, dst string) error {
			_ = os.WriteFile(dst+".partial", []byte("half"), 0o600)
			return errors.New("disk on fire")
		}
	})
	if _, err := r.svc.Run(context.Background(), Scheduled, BySchedule); err == nil || !strings.Contains(err.Error(), "disk on fire") {
		t.Fatal(err)
	}
	if r.health.class != "path" || len(r.bus.Of(domain.EvBackupFailed)) != 1 || r.bus.Of(domain.EvBackupFailed)[0].Actor != "automation" {
		t.Fatalf("%+v", r.health)
	}
	entries, _ := os.ReadDir(r.svc.Dir())
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".partial") {
			t.Fatalf("left %s", e.Name())
		}
	}
}

func TestStalePartialsAreRemovedAndLogged(t *testing.T) {
	dir := t.TempDir()
	b := filepath.Join(dir, store.BackupsDir)
	_ = os.MkdirAll(b, 0o750)
	for _, n := range []string{"lootarr-20261208T031500Z-manual.tar.gz.partial", ".snapshot-x.db", "keep.txt"} {
		_ = os.WriteFile(filepath.Join(b, n), nil, 0o600)
	}
	var logs logBuf
	New(Options{DataDir: dir, Log: slog.New(slog.NewJSONHandler(&logs, nil))})
	entries, _ := os.ReadDir(b)
	if len(entries) != 1 || entries[0].Name() != "keep.txt" {
		t.Fatal(entries)
	}
	if strings.Count(logs.String(), "stale partial backup removed") != 2 || !strings.Contains(logs.String(), `"file":".snapshot-x.db"`) {
		t.Fatal(logs.String())
	}
}

func TestListShowsEveryKindAndIgnoresOtherFiles(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	if list, err := r.svc.List(ctx); err != nil || len(list) != 0 || list == nil {
		t.Fatal("empty folder")
	}
	a, _ := r.svc.Run(ctx, Manual, ByUser)
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), "lootarr-pre-v430-20261201T101500.db"), []byte("db"), 0o600)
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), "notes.txt"), nil, 0o600)
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), "lootarr-20261101T000000Z-scheduled.tar.gz"), []byte("junk"), 0o600)
	_ = os.MkdirAll(filepath.Join(r.svc.Dir(), "lootarr-20261102T000000Z-scheduled.tar.gz"), 0o750)
	list, _ := r.svc.List(ctx)
	if len(list) != 3 || list[0].Name != a.Name || list[1].Kind != PreMigration || list[1].SchemaVersion != 430 || list[1].Restorable ||
		list[2].LootarrVersion != "" {
		t.Fatalf("%+v", list)
	}
	again, _ := r.svc.List(ctx)
	if again[0] != list[0] {
		t.Fatal("cached listing differs")
	}
}

func TestDeleteAndOpen(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	a, _ := r.svc.Run(ctx, Manual, ByUser)
	f, n, err := r.svc.Open(a.Name)
	if err != nil || n.Kind != Manual {
		t.Fatal(err)
	}
	f.Close()
	for _, bad := range []string{"../secret.key", "secret.key", "lootarr-20991208T031500Z-manual.tar.gz"} {
		if _, _, err := r.svc.Open(bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("open %s: %v", bad, err)
		}
		if err := r.svc.Delete(bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %s: %v", bad, err)
		}
	}
	if _, err := r.svc.Mark(a.Name, ByUser); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Delete(a.Name); !errors.Is(err, ErrRestorePending) {
		t.Fatal(err)
	}
	_ = r.svc.Cancel()
	if err := r.svc.Delete(a.Name); err != nil {
		t.Fatal(err)
	}
	ev := r.bus.Of(domain.EvBackupRemoved)
	if len(ev) != 1 || ev[0].Actor != "user" || ev[0].Data.(domain.BackupEventData).Reason != "deleted" || ev[0].Data.(domain.BackupEventData).SizeBytes != a.SizeBytes {
		t.Fatalf("%+v", ev)
	}
	if list, _ := r.svc.List(ctx); len(list) != 0 {
		t.Fatal("still listed")
	}
}

func TestMarkAndCancel(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	a, _ := r.svc.Run(ctx, Manual, ByUser)
	b, _ := r.svc.Run(ctx, Manual, ByUser)
	_ = os.WriteFile(filepath.Join(r.svc.Dir(), "lootarr-pre-v430-20261201T101500.db"), []byte("db"), 0o600)
	if _, err := r.svc.Mark("lootarr-pre-v430-20261201T101500.db", ByUser); !errors.Is(err, ErrNotRestorable) {
		t.Fatal(err)
	}
	if _, err := r.svc.Mark("lootarr-20991208T031500Z-manual.tar.gz", ByUser); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := r.svc.Mark("../x", ByUser); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.svc.Cancel(); !errors.Is(err, ErrNoRestore) {
		t.Fatal(err)
	}
	rec, err := r.svc.Mark(a.Name, ByUser)
	if err != nil || rec.State != Pending || rec.Archive != a.Name || rec.RequestedBy != ByUser {
		t.Fatalf("%+v %v", rec, err)
	}
	if _, err := r.svc.Mark(b.Name, ByUser); err != nil || !strings.Contains(r.logs.String(), "restore mark replaced") {
		t.Fatal("replace")
	}
	list, _ := r.svc.List(ctx)
	if !list[0].PendingRestore || list[1].PendingRestore {
		t.Fatalf("%+v", list)
	}
	got, ok, _ := r.svc.Restore()
	if !ok || got.Archive != b.Name {
		t.Fatal(got)
	}
	if err := r.svc.Cancel(); err != nil || !strings.Contains(r.logs.String(), "restore cancelled") {
		t.Fatalf("cancel: %v", err)
	}
	if _, ok, _ := r.svc.Restore(); ok {
		t.Fatal("record kept after cancel")
	}
	_ = WriteRecord(r.dir, Record{State: Done, Archive: a.Name})
	if err := r.svc.Cancel(); !errors.Is(err, ErrRestoreNotPending) {
		t.Fatal(err)
	}
	if list, _ := r.svc.List(ctx); list[0].PendingRestore || list[1].PendingRestore {
		t.Fatalf("a finished restore shows as pending: %+v", list)
	}
	_ = WriteRecord(r.dir, Record{State: Applying, Archive: a.Name})
	if _, err := r.svc.Mark(a.Name, ByUser); !errors.Is(err, ErrTransition) {
		t.Fatal(err)
	}
}
