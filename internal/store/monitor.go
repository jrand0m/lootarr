// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"

	"github.com/jrand0m/lootarr/internal/domain"
)

// setMonitored sets monitoring and the pin reason of rows of a library table
// (a constant name, never user input); it returns how many changed.
func (s *Store) setMonitored(ctx context.Context, table string, ids []int64, monitored bool, pin domain.PinReason) (int, error) {
	n := 0
	err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, id := range ids {
			res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET monitored = ?, pin_reason = ? WHERE id = ?
				AND (monitored != ? OR pin_reason != ?)`, monitored, string(pin), id, monitored, string(pin))
			if err != nil {
				return err
			}
			c, _ := res.RowsAffected()
			n += int(c)
		}
		return nil
	})
	return n, err
}
