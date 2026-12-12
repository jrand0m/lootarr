// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Progress receives what opening the store is doing, so a long backup or
// migration at startup is visible in the log and to health probes.
type Progress struct {
	Log   *slog.Logger       // nil: nothing is logged
	Phase func(phase string) // nil: phases are not reported
	Every time.Duration      // how often a running backup reports; 0 = every 30 s
	// Prepare runs under the instance lock before the secret key and the
	// database are opened, so it may replace both; an error fails the open.
	Prepare func(dir string) error
}

// DefaultProgressEvery is how often a running backup reports by default.
const DefaultProgressEvery = 30 * time.Second

func (p Progress) log() *slog.Logger {
	if p.Log == nil {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return p.Log
}

func (p Progress) report(phase string) {
	if p.Phase != nil {
		p.Phase(phase)
	}
}

// Startup phases.
const (
	PhaseBackup  = "backing up the database"
	PhaseMigrate = "migrating the database"
)

// backupPhase says how far a backup is; it never claims 100 % before the
// copy is in place.
func backupPhase(written, total int64) string {
	if total <= 0 {
		return PhaseBackup
	}
	return fmt.Sprintf("%s (%d%%)", PhaseBackup, min(written*100/total, 99))
}

// fileSize is the size of a file, 0 when it cannot be read.
func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// databaseBytes is the database with its write-ahead log.
func databaseBytes(path string) int64 {
	return fileSize(path) + fileSize(path+"-wal")
}

// backupLogged writes the pre-migration backup and logs its start, its
// progress while it runs and its end with sizes and duration.
func (p Progress) backupLogged(ctx context.Context, db *sql.DB, dbPath, dir, name string) error {
	start, total := time.Now(), databaseBytes(dbPath)
	dst := filepath.Join(dir, name)
	p.log().Info("pre-migration backup started", "to", dst, "databaseBytes", total)
	p.report(PhaseBackup)
	stop := p.watch(dst+partialSuffix, total)
	err := backup(ctx, db, dir, name)
	stop()
	took := time.Since(start).Round(time.Millisecond).String()
	if err != nil {
		p.log().Error("pre-migration backup failed", "err", err, "duration", took)
		return err
	}
	p.log().Info("pre-migration backup done", "to", dst, "backupBytes", fileSize(dst), "duration", took)
	return nil
}

// watch reports how much of a running backup is written until stop is
// called; stop returns once the reporting has ended.
func (p Progress) watch(partial string, total int64) (stop func()) {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(cmp.Or(p.Every, DefaultProgressEvery))
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				n := fileSize(partial)
				p.log().Info("pre-migration backup in progress", "writtenBytes", n, "databaseBytes", total)
				p.report(backupPhase(n, total))
			}
		}
	}()
	return func() { close(done); wg.Wait() }
}
