// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// TmpDir is where an archive is unpacked before it replaces the data.
const TmpDir = "restore.tmp"

// Restorer applies a marked restore. It runs before the database opens,
// under the instance lock, so it is the only writer of the data folder.
type Restorer struct {
	Log       *slog.Logger
	Version   string
	Now       func() time.Time
	FreeSpace func(path string) int64
}

// Prepare is the store hook that applies a pending restore at start.
func (r Restorer) Prepare(dir string) error { return r.ApplyPending(context.Background(), dir) }

// ApplyPending restores the marked archive: it unpacks and checks it,
// archives the current state, then replaces the database and the key. An
// archive that fails its checks is recorded as failed and the current data
// is kept; the start goes on. A crash while replacing resumes on the next
// start.
func (r Restorer) ApplyPending(ctx context.Context, dir string) error {
	rec, _, err := ReadRecord(dir) // no record reads as the zero record, which has nothing to apply
	if err != nil {
		return err
	}
	switch rec.State {
	case Pending:
		return r.apply(ctx, dir, rec)
	case Applying:
		r.log().Info("restore resumed", "archive", rec.Archive)
		return r.replace(dir, rec)
	}
	return nil
}

func (r Restorer) log() *slog.Logger {
	if r.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return r.Log
}

func (r Restorer) now() time.Time {
	if r.Now == nil {
		return time.Now()
	}
	return r.Now()
}

func (r Restorer) apply(ctx context.Context, dir string, rec Record) error {
	r.log().Info("restore started", "archive", rec.Archive)
	tmp := filepath.Join(dir, TmpDir)
	_ = os.RemoveAll(tmp)
	m, err := r.unpack(ctx, ArchivePath(dir, rec.Archive), tmp)
	if err != nil {
		return r.fail(dir, rec, err)
	}
	before, err := r.archiveCurrent(ctx, dir)
	if err != nil {
		return r.fail(dir, rec, err)
	}
	r.log().Info("current state archived", "file", before)
	if rec, err = rec.Apply(before, m); err != nil {
		return err
	}
	if err := WriteRecord(dir, rec); err != nil {
		return err
	}
	return r.replace(dir, rec)
}

func (r Restorer) unpack(ctx context.Context, archive, tmp string) (Manifest, error) {
	m, err := Extract(archive, tmp)
	if err != nil {
		return m, err
	}
	_, err = CheckDatabase(ctx, filepath.Join(tmp, store.DBFile))
	return m, err
}

// archiveCurrent keeps the state the restore replaces; nothing to keep on a
// data folder without a database.
func (r Restorer) archiveCurrent(ctx context.Context, dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, store.DBFile)); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	free := r.FreeSpace
	if free == nil {
		free = func(string) int64 { return 1 << 62 }
	}
	a, err := WriteNow(ctx, dir, r.Version, PreRestore, ByRestore, free)
	return a.Name, err
}

func (r Restorer) fail(dir string, rec Record, cause error) error {
	r.log().Error("restore failed", "archive", rec.Archive, "err", cause)
	_ = os.RemoveAll(filepath.Join(dir, TmpDir))
	failed, err := rec.Fail(cause.Error(), r.now().UTC())
	if err != nil {
		return err
	}
	return WriteRecord(dir, failed)
}

// replace moves the unpacked files into place; the old write-ahead log goes
// first, since it belongs to the database being replaced. Each step can run
// again after a crash.
func (r Restorer) replace(dir string, rec Record) error {
	tmp := filepath.Join(dir, TmpDir)
	for _, f := range []string{store.DBFile + "-wal", store.DBFile + "-shm"} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	for _, f := range []string{store.DBFile, store.KeyFile} {
		if err := os.Rename(filepath.Join(tmp, f), filepath.Join(dir, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_ = os.RemoveAll(tmp)
	done, err := rec.Finish(r.now().UTC())
	if err != nil {
		return err
	}
	r.log().Info("restore applied", "archive", rec.Archive, "beforeArchive", rec.BeforeArchive, "schemaVersion", rec.SchemaVersion)
	return WriteRecord(dir, done)
}

// ArchivePath is where a marked archive is: a name in the backups folder,
// or a path given on the command line.
func ArchivePath(dir, archive string) string {
	if _, ok := Parse(archive); ok {
		return filepath.Join(dir, store.BackupsDir, archive)
	}
	return archive
}

// Report publishes a finished restore's outcome once, into the database that
// is current now.
func Report(dir string, bus Publisher) error {
	rec, _, err := ReadRecord(dir) // no record reads as the zero record, which has nothing to report
	if err != nil {
		return err
	}
	rec, fire := rec.Report()
	if !fire {
		return nil
	}
	ev := domain.Event{Type: domain.EvBackupRestored, Actor: "system", Data: domain.RestoreEventData{Archive: rec.Archive,
		BeforeArchive: rec.BeforeArchive, FromVersion: rec.FromVersion, SchemaVersion: rec.SchemaVersion, RequestedBy: rec.RequestedBy}}
	if rec.State == Failed {
		ev = domain.Event{Type: domain.EvBackupRestoreFailed, Actor: "system", Data: domain.RestoreEventData{Archive: rec.Archive, Error: rec.Error}}
	}
	if _, err := bus.Publish(ev); err != nil {
		return err
	}
	return WriteRecord(dir, rec)
}
