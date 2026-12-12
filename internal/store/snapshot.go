// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// ErrSchemaNewer says a database was written by a newer lootarr.
var ErrSchemaNewer = errors.New("made by a newer lootarr")

// Snapshot writes a consistent single-file copy of the database to dst on
// the writer goroutine, so no write interleaves. The write-ahead log is
// folded into the main file first as far as readers allow; the copy holds
// every committed write either way.
func (s *Store) Snapshot(ctx context.Context, dst string) error {
	return s.onWriter(ctx, func() error {
		if _, err := s.write.ExecContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)"); err != nil {
			return err
		}
		return copyInto(ctx, s.write, dst)
	})
}

// SnapshotLive copies the database in dir to dst through its own connection,
// so it works beside a running server: SQLite gives the copy one consistent
// read.
func SnapshotLive(ctx context.Context, dir, dst string) error {
	db, err := openLiveDB(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	return copyInto(ctx, db, dst)
}

// copyInto writes the copy under a partial name and renames it once
// complete; a failed copy is removed.
func copyInto(ctx context.Context, db *sql.DB, dst string) error {
	tmp := dst + partialSuffix
	_, err := db.ExecContext(ctx, "VACUUM INTO ?", tmp)
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// SchemaVersion is the highest migration applied to the open database.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	return highestApplied(ctx, s.read)
}

// CheckSchema reads the schema version of the database file at path without
// changing it; ErrSchemaNewer when it holds a migration this lootarr does not
// know.
func CheckSchema(ctx context.Context, path string) (int, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	ms, err := loadMigrations(migrationFS)
	if err != nil {
		return 0, err
	}
	applied, err := readApplied(ctx, db)
	if err != nil {
		return 0, fmt.Errorf("read schema of %s: %w", path, err)
	}
	if v, ok := unknownVersion(applied, ms); ok {
		return v, fmt.Errorf("schema v%d: %w", v, ErrSchemaNewer)
	}
	return top(applied), nil
}

// readApplied reads the migration ledger without creating it.
func readApplied(ctx context.Context, db *sql.DB) (map[int]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	applied := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	return applied, rows.Err()
}

func highestApplied(ctx context.Context, db *sql.DB) (int, error) {
	applied, err := readApplied(ctx, db)
	return top(applied), err
}

func top(applied map[int]bool) int {
	v := 0
	for a := range applied {
		v = max(v, a)
	}
	return v
}
