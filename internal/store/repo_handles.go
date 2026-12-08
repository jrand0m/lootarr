// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	"github.com/jrand0m/lootarr/internal/handle"
)

// ErrNoHandle is returned when every handle drawn for a download was taken.
var ErrNoHandle = errors.New("no free download handle found")

// maxHandleDraws bounds the draws for one download: with handles unique
// among the few downloads in the clients, a taken one is rare.
const maxHandleDraws = 8

func newHandle() (string, error) { return handle.New(rand.Reader) }

// withHandle runs write with drawn handles until one is free.
func (r Queue) withHandle(write func(h string) error) error {
	for range maxHandleDraws {
		h, err := r.s.drawHandle()
		if err != nil {
			return err
		}
		if err := write(h); !handleTaken(err) {
			return err
		}
	}
	return ErrNoHandle
}

// handleTaken reports a write refused because the handle is in use.
func handleTaken(err error) bool {
	return err != nil && strings.Contains(err.Error(), "downloads.handle")
}

// AssignHandles gives a handle to every download not removed that has
// none (rows from before handles existed). Running it again changes
// nothing; it returns how many it gave.
func (r Queue) AssignHandles(ctx context.Context) (int, error) {
	n := 0
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		ids, err := missingHandles(ctx, tx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.withHandle(func(h string) error {
				_, err := tx.ExecContext(ctx, "UPDATE downloads SET handle = ? WHERE id = ?", h, id)
				return err
			}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func missingHandles(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM downloads WHERE handle IS NULL AND state <> 'removed' ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
