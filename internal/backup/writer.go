// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
)

// snapshotPrefix names the database copy an archive is built from; it is
// removed once the archive is written.
const snapshotPrefix = ".snapshot-"

// watchEvery is how often the database copy's growth is checked.
const watchEvery = 200 * time.Millisecond

// writer builds one archive in the backups folder of dir.
type writer struct {
	dir      string
	version  string
	now      func() time.Time
	snapshot func(ctx context.Context, dst string) error
	free     func(path string) int64
	progress func(pct int, msg string) // nil: not reported
}

// write copies the database, then packs the copy and the secret key into
// the archive. Copying is the first half of the progress, packing the second.
func (w writer) write(ctx context.Context, kind Kind, by string) (Archive, error) {
	if err := w.checkSpace(); err != nil {
		return Archive{}, err
	}
	backups := filepath.Join(w.dir, store.BackupsDir)
	if err := os.MkdirAll(backups, 0o750); err != nil {
		return Archive{}, err
	}
	at := w.now().UTC()
	name := Unique(kind, at, func(n string) bool { _, err := os.Stat(filepath.Join(backups, n)); return err == nil })
	snap := filepath.Join(backups, snapshotPrefix+name+".db")
	defer os.Remove(snap)
	stop := w.watch(snap+".partial", databaseBytes(w.dir))
	err := w.snapshot(ctx, snap)
	stop()
	if err != nil {
		return Archive{}, fmt.Errorf("copy the database: %w", err)
	}
	return w.pack(ctx, filepath.Join(backups, name), snap, Manifest{Format: FormatVersion, Kind: kind, CreatedAt: at,
		LootarrVersion: w.version, RequestedBy: by})
}

func (w writer) pack(ctx context.Context, dst, snap string, m Manifest) (Archive, error) {
	var err error
	if m.SchemaVersion, err = store.CheckSchema(ctx, snap); err != nil {
		return Archive{}, err
	}
	key, err := os.ReadFile(filepath.Join(w.dir, store.KeyFile))
	if err != nil {
		return Archive{}, err
	}
	total := store.FileSize(snap)
	w.report(50, "Writing the archive")
	size, err := writeArchive(dst, snap, key, m, func(n int64) { w.report(50+share(n, total, 49), "Writing the archive") })
	if err != nil {
		return Archive{}, fmt.Errorf("write the archive: %w", err)
	}
	return Archive{Name: filepath.Base(dst), Kind: m.Kind, CreatedAt: m.CreatedAt, SizeBytes: size, LootarrVersion: m.LootarrVersion,
		SchemaVersion: m.SchemaVersion, Restorable: true}, nil
}

func (w writer) report(pct int, msg string) {
	if w.progress != nil {
		w.progress(pct, msg)
	}
}

// checkSpace wants room for 1.1 × the database before anything is written.
func (w writer) checkSpace() error {
	need := databaseBytes(w.dir) * 11 / 10
	if free := w.free(w.dir); free < need {
		return fmt.Errorf("%w: %d bytes free, %d needed", ErrInsufficientSpace, free, need)
	}
	return nil
}

// watch reports the growth of the database copy until stop is called.
func (w writer) watch(partial string, total int64) (stop func()) {
	if w.progress == nil || total <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(watchEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				w.report(min(share(store.FileSize(partial), total, 49), 49), "Copying the database")
			}
		}
	}()
	return func() { close(done); wg.Wait() }
}

// share scales n of total to of; 0 when total is not positive.
func share(n, total int64, of int) int {
	if total <= 0 {
		return 0
	}
	return int(n * int64(of) / total)
}

func databaseBytes(dir string) int64 {
	return store.DatabaseBytes(filepath.Join(dir, store.DBFile))
}

// WriteNow writes an archive of the database in dir through its own
// connection, beside a running server or without one (command line, and the
// state a restore replaces). It runs no retention.
func WriteNow(ctx context.Context, dir, version string, kind Kind, by string, free func(string) int64) (Archive, error) {
	if _, err := os.Stat(filepath.Join(dir, store.DBFile)); err != nil {
		return Archive{}, fmt.Errorf("no lootarr database in %s", dir)
	}
	w := writer{dir: dir, version: version, now: time.Now, free: free,
		snapshot: func(ctx context.Context, dst string) error { return store.SnapshotLive(ctx, dir, dst) }}
	return w.write(ctx, kind, by)
}
