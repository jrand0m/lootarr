// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/backup"
	"github.com/jrand0m/lootarr/internal/rootfolders"
	"github.com/jrand0m/lootarr/internal/store"
)

// backupNow writes a manual archive beside a running server or without one.
func (c cli) backupNow(ctx context.Context) int {
	cfg, ok := c.load()
	if !ok {
		return 2
	}
	a, err := backup.WriteNow(ctx, cfg.Data.Dir, version, backup.Manual, backup.ByCLI, rootfolders.FreeSpace)
	if err != nil {
		fmt.Fprintln(c.stderr, "lootarr backup:", err)
		return 1
	}
	newLogger(c, cfg.Log.Level).Info("backup written", "file", a.Name, "sizeBytes", a.SizeBytes)
	fmt.Fprintf(c.stdout, "%s\t%d bytes\n", filepath.Join(cfg.Data.Dir, store.BackupsDir, a.Name), a.SizeBytes)
	return 0
}

// restoreNow replaces the database and key with an archive's while lootarr
// is stopped; the state it replaces is kept as a before-restore archive.
func (c cli) restoreNow(ctx context.Context, args []string) int {
	cfg, ok := c.load()
	if !ok {
		return 2
	}
	if len(args) != 1 {
		fmt.Fprintln(c.stderr, "usage: lootarr restore <archive>")
		return 2
	}
	archive, err := restoreTarget(args[0])
	if err != nil {
		fmt.Fprintln(c.stderr, "lootarr restore:", err)
		return 1
	}
	dir := cfg.Data.Dir
	var rec backup.Record
	err = store.Exclusive(dir, func() error {
		var err error
		rec, err = restoreLocked(ctx, dir, archive, backup.Restorer{Log: newLogger(c, cfg.Log.Level), Version: version, FreeSpace: rootfolders.FreeSpace})
		return err
	})
	return c.restoreResult(dir, rec, err)
}

// restoreTarget is a name in the backups folder or a path to an archive.
func restoreTarget(arg string) (string, error) {
	if strings.HasSuffix(arg, ".db") {
		return "", errors.New("not a backup archive; restore a .tar.gz archive")
	}
	if _, ok := backup.Parse(arg); ok {
		return arg, nil
	}
	return filepath.Abs(arg)
}

func restoreLocked(ctx context.Context, dir, archive string, r backup.Restorer) (backup.Record, error) {
	rec, _ := backup.Mark(nil, archive, backup.ByCLI, time.Now().UTC()) // a fresh mark is always allowed
	if err := backup.WriteRecord(dir, rec); err != nil {
		return rec, err
	}
	if err := r.ApplyPending(ctx, dir); err != nil {
		return rec, err
	}
	rec, _, err := backup.ReadRecord(dir)
	if err == nil && rec.State == backup.Failed {
		err = backup.RemoveRecord(dir) // nothing changed: nothing to report on the next start
	}
	return rec, err
}

func (c cli) restoreResult(dir string, rec backup.Record, err error) int {
	switch {
	case errors.Is(err, store.ErrLocked):
		fmt.Fprintf(c.stderr, "lootarr is running on %s; use Restore on next start in System › Backups\n", dir)
		return 1
	case err != nil:
		fmt.Fprintln(c.stderr, "lootarr restore:", err)
		return 1
	case rec.State == backup.Failed:
		fmt.Fprintln(c.stderr, "lootarr restore:", rec.Error)
		return 1
	}
	fmt.Fprintf(c.stdout, "restored %s\nbefore-restore archive %s\nschema version %d\n", rec.Archive, rec.BeforeArchive, rec.SchemaVersion)
	return 0
}
