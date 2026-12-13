// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
)

func openCopy(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestSnapshotIsConsistentWhileWritesRun(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	ctx := context.Background()
	var n atomic.Int64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				if err := s.Settings().Set(ctx, "w"+strconv.Itoa(w)+"-"+strconv.Itoa(i), "x"); err == nil {
					n.Add(1)
				}
			}
		}()
	}
	for n.Load() < 20 {
		runtime.Gosched()
	}
	dst := filepath.Join(dir, "out", "copy.db")
	_ = os.MkdirAll(filepath.Dir(dst), 0o750)
	if err := s.Snapshot(ctx, dst); err != nil {
		t.Fatal(err)
	}
	before := n.Load()
	close(stop)
	wg.Wait()
	db := openCopy(t, dst)
	var ok string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&ok); err != nil || ok != "ok" {
		t.Fatalf("integrity %q %v", ok, err)
	}
	var rows int64
	if err := db.QueryRow("SELECT count(*) FROM settings WHERE key LIKE 'w%'").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows < 20 || rows > before {
		t.Fatalf("copy holds %d rows; committed before the copy ended: %d", rows, before)
	}
	if _, err := os.Stat(dst + "-wal"); err == nil {
		t.Fatal("copy has a WAL beside it")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), "*"+partialSuffix)); len(left) != 0 {
		t.Fatalf("partial left: %v", left)
	}
}

func TestFailedSnapshotLeavesNoPartialAndKeepsOthers(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	out := filepath.Join(dir, "out")
	other := filepath.Join(out, "other.db"+partialSuffix)
	_ = os.MkdirAll(filepath.Join(out, "copy.db", "keep"), 0o750)
	if err := os.WriteFile(other, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Snapshot(context.Background(), filepath.Join(out, "copy.db")); err == nil {
		t.Fatal("a snapshot over a folder must fail")
	}
	if _, err := os.Stat(filepath.Join(out, "copy.db"+partialSuffix)); !os.IsNotExist(err) {
		t.Fatalf("partial left: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("another partial was removed: %v", err)
	}
}

func TestSnapshotLiveCopiesBesideARunningStore(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	ctx := context.Background()
	if err := s.Settings().Set(ctx, "k", "v"); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "live.db")
	if err := SnapshotLive(ctx, dir, dst); err != nil {
		t.Fatal(err)
	}
	var v string
	if err := openCopy(t, dst).QueryRow("SELECT value FROM settings WHERE key='k'").Scan(&v); err != nil || v != "v" {
		t.Fatalf("live copy: %q %v", v, err)
	}
	if err := SnapshotLive(ctx, t.TempDir(), dst); err == nil {
		t.Fatal("a dir without a database must fail")
	}
}

func TestSchemaVersionAndCheckSchema(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	ctx := context.Background()
	ms, _ := loadMigrations(migrationFS)
	top := ms[len(ms)-1].version
	if v, err := s.SchemaVersion(ctx); err != nil || v != top {
		t.Fatalf("schema version %d %v, want %d", v, err, top)
	}
	dst := filepath.Join(t.TempDir(), "c.db")
	if err := s.Snapshot(ctx, dst); err != nil {
		t.Fatal(err)
	}
	if v, err := CheckSchema(ctx, dst); err != nil || v != top {
		t.Fatalf("check current: %d %v", v, err)
	}
	older := filepath.Join(t.TempDir(), "o.db")
	db, _ := openDB(older, false, 1)
	if err := applyMigrations(ctx, db, ms[:3], older, t.TempDir(), Progress{}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if v, err := CheckSchema(ctx, older); err != nil || v != ms[2].version {
		t.Fatalf("check older: %d %v", v, err)
	}
	newer := filepath.Join(t.TempDir(), "n.db")
	db, _ = openDB(newer, false, 1)
	ext := append(append([]migration(nil), ms...), migration{top + 1, "x.sql", "CREATE TABLE zz (a INTEGER);"})
	if err := applyMigrations(ctx, db, ext, newer, t.TempDir(), Progress{}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := CheckSchema(ctx, newer); !errors.Is(err, ErrSchemaNewer) {
		t.Fatalf("check newer: %v", err)
	}
	junk := filepath.Join(t.TempDir(), "j.db")
	_ = os.WriteFile(junk, bytes.Repeat([]byte("garbage!"), 1024), 0o600)
	if v, err := CheckSchema(ctx, junk); err == nil || v != 0 {
		t.Fatalf("garbage accepted: %d %v", v, err)
	}
	empty := filepath.Join(t.TempDir(), "e.db")
	db, _ = openDB(empty, false, 1)
	if _, err := db.ExecContext(ctx, "CREATE TABLE schema_migrations (version INTEGER)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if v, err := CheckSchema(ctx, empty); err != nil || v != 0 {
		t.Fatalf("check empty ledger: %d %v", v, err)
	}
	if _, err := os.Stat(junk + "-wal"); err == nil {
		t.Fatal("check wrote beside the file")
	}
}

func TestPrepareRunsUnderTheLockBeforeTheKeyIsRead(t *testing.T) {
	dir := t.TempDir()
	key := bytes.Repeat([]byte{7}, KeySize)
	var locked bool
	s, err := OpenWith(context.Background(), dir, Progress{Prepare: func(d string) error {
		_, err := acquireLock(filepath.Join(d, LockFile))
		locked = errors.Is(err, ErrLocked)
		return os.WriteFile(filepath.Join(d, KeyFile), key, 0o600)
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !locked {
		t.Fatal("prepare ran without the lock")
	}
	if !bytes.Equal(s.aead.key, key) {
		t.Fatal("the store did not use the key prepare wrote")
	}
}

func TestPrepareErrorFailsOpenAndReleasesTheLock(t *testing.T) {
	dir := t.TempDir()
	boom := errors.New("boom")
	if _, err := OpenWith(context.Background(), dir, Progress{Prepare: func(string) error { return boom }}); !errors.Is(err, boom) {
		t.Fatalf("open: %v", err)
	}
	open(t, dir) // the lock is free again
}

func TestExclusiveRunsUnderTheLock(t *testing.T) {
	dir := t.TempDir()
	ran := false
	if err := Exclusive(dir, func() error {
		_, err := acquireLock(filepath.Join(dir, LockFile))
		ran = errors.Is(err, ErrLocked)
		return nil
	}); err != nil || !ran {
		t.Fatalf("exclusive: %v ran=%v", err, ran)
	}
	boom := errors.New("boom")
	if err := Exclusive(dir, func() error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("fn error: %v", err)
	}
	open(t, dir)
	if err := Exclusive(dir, func() error { t.Fatal("ran while locked"); return nil }); !errors.Is(err, ErrLocked) {
		t.Fatalf("held lock: %v", err)
	}
}
