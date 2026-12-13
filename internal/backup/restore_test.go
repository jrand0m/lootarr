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
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// restoreRig is a data folder with an archive of state "v1", then changed
// to "v2" and closed, ready for a restore at start.
type restoreRig struct {
	dir     string
	archive string
	logs    *logBuf
	r       Restorer
}

func setting(t *testing.T, dir string) string {
	t.Helper()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	v, _, _ := st.Settings().Get(context.Background(), "k")
	return v
}

func newRestoreRig(t *testing.T) *restoreRig {
	t.Helper()
	rg := newRig(t)
	a, err := rg.svc.Run(context.Background(), Manual, ByUser)
	if err != nil {
		t.Fatal(err)
	}
	_ = rg.st.Settings().Set(context.Background(), "k", "v2")
	_ = rg.st.Close()
	logs := &logBuf{}
	return &restoreRig{dir: rg.dir, archive: a.Name, logs: logs,
		r: Restorer{Log: slog.New(slog.NewJSONHandler(logs, nil)), Version: "0.17.0", Now: (&clock{t: at}).Now}}
}

func (rr *restoreRig) mark(t *testing.T, archive string) {
	t.Helper()
	rec, _ := Mark(nil, archive, ByUser, at)
	if err := WriteRecord(rr.dir, rec); err != nil {
		t.Fatal(err)
	}
}

func TestApplyPendingRestoresTheArchive(t *testing.T) {
	rr := newRestoreRig(t)
	oldKey, _ := os.ReadFile(filepath.Join(rr.dir, store.KeyFile))
	rr.mark(t, rr.archive)
	_ = os.WriteFile(filepath.Join(rr.dir, store.DBFile+"-wal"), []byte("stale"), 0o600)
	if err := rr.r.ApplyPending(context.Background(), rr.dir); err != nil {
		t.Fatal(err)
	}
	rec, _, _ := ReadRecord(rr.dir)
	if rec.State != Done || rec.FinishedAt == nil || !strings.HasSuffix(rec.BeforeArchive, "-pre-restore.tar.gz") || rec.FromVersion != "0.17.0" || rec.SchemaVersion == 0 {
		t.Fatalf("%+v", rec)
	}
	if _, err := os.Stat(filepath.Join(rr.dir, TmpDir)); !os.IsNotExist(err) {
		t.Fatal("restore.tmp left")
	}
	if _, err := os.Stat(filepath.Join(rr.dir, store.DBFile+"-wal")); !os.IsNotExist(err) {
		t.Fatal("old WAL kept")
	}
	if got := setting(t, rr.dir); got != "v" {
		t.Fatalf("restored setting %q", got)
	}
	before := t.TempDir()
	if _, err := Extract(filepath.Join(rr.dir, store.BackupsDir, rec.BeforeArchive), before); err != nil {
		t.Fatal(err)
	}
	if got := setting(t, before); got != "v2" {
		t.Fatalf("the before-restore archive holds %q", got)
	}
	if k, _ := os.ReadFile(filepath.Join(before, store.KeyFile)); !bytes.Equal(k, oldKey) {
		t.Fatal("before-restore key")
	}
	for _, msg := range []string{"restore started", "current state archived", "restore applied"} {
		if !strings.Contains(rr.logs.String(), `"msg":"`+msg+`"`) {
			t.Errorf("no %q in %s", msg, rr.logs.String())
		}
	}
}

func TestACorruptArchiveKeepsTheCurrentData(t *testing.T) {
	rr := newRestoreRig(t)
	path := filepath.Join(rr.dir, store.BackupsDir, rr.archive)
	raw, _ := os.ReadFile(path)
	_ = os.WriteFile(path, raw[:1000], 0o600)
	rr.mark(t, rr.archive)
	if err := rr.r.ApplyPending(context.Background(), rr.dir); err != nil {
		t.Fatal("a corrupt archive must not stop the start")
	}
	rec, _, _ := ReadRecord(rr.dir)
	if rec.State != Failed || rec.Error == "" || rec.BeforeArchive != "" {
		t.Fatalf("%+v", rec)
	}
	if setting(t, rr.dir) != "v2" || !strings.Contains(rr.logs.String(), `"msg":"restore failed"`) {
		t.Fatal("current data replaced or not logged")
	}
	if entries, _ := os.ReadDir(filepath.Join(rr.dir, store.BackupsDir)); len(entries) != 1 {
		t.Fatal("a before-restore archive was written for a failed check")
	}
}

func TestAnArchiveFromANewerLootarrIsRefused(t *testing.T) {
	rr := newRestoreRig(t)
	work := t.TempDir()
	path := filepath.Join(rr.dir, store.BackupsDir, rr.archive)
	m, _ := Extract(path, work)
	db, _ := openRW(filepath.Join(work, store.DBFile))
	_, _ = db.Exec("INSERT INTO schema_migrations (version) VALUES (999999)")
	db.Close()
	newer := filepath.Join(rr.dir, store.BackupsDir, "lootarr-20261209T000000Z-manual.tar.gz")
	key, _ := os.ReadFile(filepath.Join(work, store.KeyFile))
	if _, err := writeArchive(newer, filepath.Join(work, store.DBFile), key, m, nil); err != nil {
		t.Fatal(err)
	}
	rr.mark(t, filepath.Base(newer))
	_ = rr.r.ApplyPending(context.Background(), rr.dir)
	rec, _, _ := ReadRecord(rr.dir)
	if rec.State != Failed || !strings.Contains(rec.Error, "made by a newer lootarr") || setting(t, rr.dir) != "v2" {
		t.Fatalf("%+v", rec)
	}
}

func TestAFailedBeforeRestoreArchiveReplacesNothing(t *testing.T) {
	rr := newRestoreRig(t)
	rr.mark(t, rr.archive)
	rr.r.FreeSpace = func(string) int64 { return 0 }
	_ = rr.r.ApplyPending(context.Background(), rr.dir)
	rec, _, _ := ReadRecord(rr.dir)
	if rec.State != Failed || !strings.Contains(rec.Error, "free space") || setting(t, rr.dir) != "v2" {
		t.Fatalf("%+v", rec)
	}
}

func TestACrashWhileReplacingResumes(t *testing.T) {
	rr := newRestoreRig(t)
	tmp := filepath.Join(rr.dir, TmpDir)
	m, err := Extract(filepath.Join(rr.dir, store.BackupsDir, rr.archive), tmp)
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := Mark(nil, rr.archive, ByUser, at)
	rec, _ = rec.Apply("before.tar.gz", m)
	_ = WriteRecord(rr.dir, rec)
	// the database was moved before the crash; the key was not
	_ = os.Remove(filepath.Join(rr.dir, store.DBFile))
	_ = os.Rename(filepath.Join(tmp, store.DBFile), filepath.Join(rr.dir, store.DBFile))
	_ = os.WriteFile(filepath.Join(rr.dir, store.DBFile+"-wal"), []byte("stale"), 0o600)
	if err := rr.r.ApplyPending(context.Background(), rr.dir); err != nil {
		t.Fatal(err)
	}
	got, _, _ := ReadRecord(rr.dir)
	if got.State != Done || got.BeforeArchive != "before.tar.gz" || got.FinishedAt == nil || got.FinishedAt.After(at.Add(time.Hour)) ||
		setting(t, rr.dir) != "v" {
		t.Fatalf("%+v", got)
	}
	if !strings.Contains(rr.logs.String(), "restore resumed") {
		t.Fatal(rr.logs.String())
	}
}

func TestNothingToRestore(t *testing.T) {
	dir := t.TempDir()
	r := Restorer{}
	if err := r.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	_ = WriteRecord(dir, Record{State: Done, Archive: "x"})
	if err := r.ApplyPending(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := ReadRecord(dir); rec.State != Done {
		t.Fatal("a done record changed")
	}
	_ = os.WriteFile(filepath.Join(dir, RecordFile), []byte("{"), 0o600)
	if err := r.ApplyPending(context.Background(), dir); err == nil {
		t.Fatal("an unreadable record is ignored")
	}
}

func TestRestoreIntoAnEmptyFolder(t *testing.T) {
	rr := newRestoreRig(t)
	empty := t.TempDir()
	rec, _ := Mark(nil, filepath.Join(rr.dir, store.BackupsDir, rr.archive), ByCLI, at)
	_ = WriteRecord(empty, rec)
	if err := rr.r.ApplyPending(context.Background(), empty); err != nil {
		t.Fatal(err)
	}
	got, _, _ := ReadRecord(empty)
	if got.State != Done || got.BeforeArchive != "" || setting(t, empty) != "v" {
		t.Fatalf("%+v", got)
	}
}

func TestReportPublishesTheOutcomeOnce(t *testing.T) {
	dir := t.TempDir()
	bus := &testkit.Recorder{}
	if err := Report(dir, bus); err != nil || len(bus.All()) != 0 {
		t.Fatal("no record")
	}
	_ = WriteRecord(dir, Record{State: Done, Archive: "a", BeforeArchive: "b", FromVersion: "0.17.0", SchemaVersion: 430, RequestedBy: ByUser})
	_ = Report(dir, bus)
	_ = Report(dir, bus)
	ev := bus.Of(domain.EvBackupRestored)
	if len(ev) != 1 || ev[0].Actor != "system" || ev[0].Data.(domain.RestoreEventData) != (domain.RestoreEventData{Archive: "a", BeforeArchive: "b",
		FromVersion: "0.17.0", SchemaVersion: 430, RequestedBy: ByUser}) {
		t.Fatalf("%+v", ev)
	}
	_ = WriteRecord(dir, Record{State: Failed, Archive: "c", Error: "broken"})
	_ = Report(dir, bus)
	f := bus.Of(domain.EvBackupRestoreFailed)
	if len(f) != 1 || f[0].Data.(domain.RestoreEventData) != (domain.RestoreEventData{Archive: "c", Error: "broken"}) {
		t.Fatalf("%+v", f)
	}
	_ = WriteRecord(dir, Record{State: Done, Archive: "d"})
	if err := Report(dir, failingBus{}); err == nil {
		t.Fatal("publish error swallowed")
	}
	if rec, _, _ := ReadRecord(dir); rec.Reported {
		t.Fatal("marked reported though the publish failed")
	}
}

type failingBus struct{}

func (failingBus) Publish(ev domain.Event) (domain.Event, error) { return ev, errors.New("down") }

func TestArchivePath(t *testing.T) {
	if got := ArchivePath("/d", "lootarr-20261208T031500Z-manual.tar.gz"); got != filepath.Join("/d", "backups", "lootarr-20261208T031500Z-manual.tar.gz") {
		t.Fatal(got)
	}
	if got := ArchivePath("/d", "/elsewhere/x.tar.gz"); got != "/elsewhere/x.tar.gz" {
		t.Fatal(got)
	}
}
