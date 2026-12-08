// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// phases records what startup reported, safely across goroutines.
type phases struct {
	mu   sync.Mutex
	list []string
}

func (p *phases) add(s string) { p.mu.Lock(); p.list = append(p.list, s); p.mu.Unlock() }

func (p *phases) all() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.list...)
}

func TestPreMigrationBackupIsLoggedAndReported(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	path := filepath.Join(dir, DBFile)
	db, err := openDB(path, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	v1 := []migration{{1, "0001_a.sql", "CREATE TABLE a (x INTEGER);"}}
	if err := applyMigrations(ctx, db, v1, path, filepath.Join(dir, "b"), Progress{}); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	var seen phases
	p := Progress{Log: slog.New(slog.NewJSONHandler(&logs, nil)), Phase: seen.add}
	v2 := append(v1, migration{2, "0002_b.sql", "CREATE TABLE b (y INTEGER);"})
	if err := applyMigrations(ctx, db, v2, path, filepath.Join(dir, "b"), p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"msg":"pre-migration backup started"`, `"databaseBytes":`, `"msg":"pre-migration backup done"`,
		`"backupBytes":`, `"duration":`, `"msg":"applying migrations"`, `"pending":1`, `"msg":"migrations applied"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %s:\n%s", want, logs.String())
		}
	}
	if got := strings.Join(seen.all(), "|"); got != "backing up the database|migrating the database" {
		t.Errorf("phases %q", got)
	}
}

func TestFailedBackupLeavesNoFileBehind(t *testing.T) {
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, DBFile), false, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	backups := filepath.Join(dir, "b")
	// the final name is taken by a folder, so the backup cannot be put in place
	if err := os.MkdirAll(filepath.Join(backups, "x.db", "keep"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := backup(context.Background(), db, backups, "x.db"); err == nil {
		t.Fatal("backup over a folder must fail")
	}
	left, _ := filepath.Glob(filepath.Join(backups, "*"+partialSuffix))
	if len(left) != 0 {
		t.Fatalf("half-written backup left behind: %v", left)
	}
}

func TestBackupClearsHalfWrittenFilesOfAnInterruptedRun(t *testing.T) {
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, DBFile), false, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	backups := filepath.Join(dir, "b")
	stale := filepath.Join(backups, "lootarr-pre-v9-old.db"+partialSuffix)
	_ = os.MkdirAll(backups, 0o750)
	if err := os.WriteFile(stale, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := backup(context.Background(), db, backups, "new.db"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale half-written backup kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(backups, "new.db")); err != nil {
		t.Fatal(err)
	}
}

func TestLongBackupReportsItsProgress(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "growing")
	if err := os.WriteFile(file, make([]byte, 250), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	var mu sync.Mutex
	var seen phases
	p := Progress{Log: slog.New(slog.NewJSONHandler(syncWriter{&mu, &logs}, nil)), Phase: seen.add, Every: time.Millisecond}
	stop := p.watch(file, 1000)
	deadline := time.Now().Add(5 * time.Second)
	for len(seen.all()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	stop()
	if got := seen.all(); len(got) == 0 || got[0] != "backing up the database (25%)" {
		t.Fatalf("phases %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(logs.String(), `"msg":"pre-migration backup in progress","writtenBytes":250,"databaseBytes":1000`) {
		t.Fatalf("log: %s", logs.String())
	}
}

func TestBackupPhaseNeverClaimsDoneEarly(t *testing.T) {
	for _, tc := range []struct {
		written, total int64
		want           string
	}{
		{0, 0, "backing up the database"},
		{0, 1, "backing up the database (0%)"},
		{500, 1000, "backing up the database (50%)"},
		{1200, 1000, "backing up the database (99%)"},
	} {
		if got := backupPhase(tc.written, tc.total); got != tc.want {
			t.Errorf("%d/%d: %q, want %q", tc.written, tc.total, got, tc.want)
		}
	}
}

type syncWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (s syncWriter) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(b)
}

func TestDatabaseBytesCountTheWriteAheadLog(t *testing.T) {
	db := filepath.Join(t.TempDir(), DBFile)
	if err := os.WriteFile(db, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db+"-wal", make([]byte, 30), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := databaseBytes(db); n != 130 {
		t.Fatalf("%d, want 130", n)
	}
	if n := databaseBytes(filepath.Join(t.TempDir(), "missing.db")); n != 0 {
		t.Fatalf("a missing database counts %d bytes", n)
	}
}
