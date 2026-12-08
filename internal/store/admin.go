// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ErrNoAdmin means the first-run setup has not happened yet, so there is no
// admin password to replace.
var ErrNoAdmin = errors.New("no admin user is set up yet")

// ReadAPIKey reads the API key without taking the data dir, so a local
// tool can reach the server that holds it (the MCP stdio bridge).
func ReadAPIKey(ctx context.Context, dir string) (string, error) {
	key, err := os.ReadFile(filepath.Join(dir, KeyFile))
	if err != nil {
		return "", fmt.Errorf("no lootarr secret key in %s: %w", dir, err)
	}
	box, err := newBox(key)
	if err != nil {
		return "", err
	}
	db, err := openDB(filepath.Join(dir, DBFile), true, 1)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var sealed string
	if err := db.QueryRowContext(ctx, "SELECT key_sealed FROM api_key WHERE id = 1").Scan(&sealed); err != nil {
		return "", fmt.Errorf("no API key in %s: %w", dir, err)
	}
	return box.open(sealed)
}

// ResetAdminPassword replaces the admin password hash (and the username when
// one is given) and signs every session out. It opens the database file
// directly instead of through Open, so it works while a server holds the data
// dir: SQLite serialises this one transaction with the server's own writer,
// and the server reads credentials from the database on every login.
func ResetAdminPassword(ctx context.Context, dir, username, hash string) error {
	db, err := openLiveDB(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE admin_user
		SET password_hash = ?, username = COALESCE(NULLIF(?, ''), username), updated_at = ?
		WHERE id = 1`, hash, username, ms(time.Now()))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoAdmin
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetRateLimits deletes learned rate limit records from the database in
// dir: all of them when keys is empty, else the named ones. It returns the
// keys it removed and the named keys it did not find.
func ResetRateLimits(ctx context.Context, dir string, keys []string) (removed, unknown []string, err error) {
	db, err := openLiveDB(dir)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	have, err := learnedKeys(ctx, db)
	if err != nil {
		return nil, nil, err
	}
	if len(keys) == 0 {
		keys = slices.Sorted(maps.Keys(have))
	}
	return forgetKeys(ctx, db, have, keys)
}

// openLiveDB opens the database file in dir for writing beside a running server.
func openLiveDB(dir string) (*sql.DB, error) {
	path := filepath.Join(dir, DBFile)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no lootarr database in %s: %w", dir, err)
	}
	return openDB(path, false, 1)
}

func learnedKeys(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT key FROM rate_limits")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		have[k] = true
	}
	return have, rows.Err()
}

func forgetKeys(ctx context.Context, db *sql.DB, have map[string]bool, keys []string) (removed, unknown []string, err error) {
	for _, k := range keys {
		if !have[k] {
			unknown = append(unknown, k)
			continue
		}
		if _, err := db.ExecContext(ctx, "DELETE FROM rate_limits WHERE key = ?", k); err != nil {
			return removed, unknown, err
		}
		removed = append(removed, k)
	}
	return removed, unknown, nil
}
