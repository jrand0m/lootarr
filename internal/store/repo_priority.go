// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"time"
)

// Priorities persists prioritised downloads, their racing groups and the
// rescue searches (one writer: the rescuer). The rescue record itself is
// opaque JSON here.
type Priorities struct{ s *Store }

// Priorities returns the priorities repository.
func (s *Store) Priorities() Priorities { return Priorities{s} }

// PriorityRow is one prioritised download with its rescue record.
type PriorityRow struct {
	ID         int64
	DownloadID int64
	Data       []byte
}

// RescuePair is one member of a racing group.
type RescuePair struct {
	DownloadID int64
	Group      int64
	ReplacedBy int64
	CreatedAt  time.Time
}

// RescueSearch is one rescue search sent anew.
type RescueSearch struct {
	At       time.Time
	Priority int64
	Item     string
}

// Create inserts a priority and returns its id.
func (r Priorities) Create(ctx context.Context, download int64, data []byte) (int64, error) {
	var id int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO priorities (download_id, data) VALUES (?, ?)`, download, string(data))
		if err == nil {
			id, err = res.LastInsertId()
		}
		return err
	})
	return id, err
}

// Save updates a priority: its download (moved by a switch) and record.
func (r Priorities) Save(ctx context.Context, row PriorityRow) error {
	return r.s.exec(ctx, `UPDATE priorities SET download_id = ?, data = ? WHERE id = ?`, row.DownloadID, string(row.Data), row.ID)
}

// Delete removes a priority.
func (r Priorities) Delete(ctx context.Context, id int64) error {
	return r.s.exec(ctx, `DELETE FROM priorities WHERE id = ?`, id)
}

// All lists every priority, oldest first.
func (r Priorities) All(ctx context.Context) ([]PriorityRow, error) {
	rows, err := r.s.R().QueryContext(ctx, `SELECT id, download_id, data FROM priorities ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PriorityRow
	for rows.Next() {
		var p PriorityRow
		var data string
		if err := rows.Scan(&p.ID, &p.DownloadID, &data); err != nil {
			return nil, err
		}
		p.Data = []byte(data)
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddPairs puts downloads in racing groups in one transaction (again: a
// download's row is replaced).
func (r Priorities) AddPairs(ctx context.Context, pairs ...RescuePair) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, p := range pairs {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO rescue_pairs (download_id, group_id, replaced_by, created_at)
				VALUES (?, ?, ?, ?)`, p.DownloadID, p.Group, p.ReplacedBy, ms(p.CreatedAt)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Pairs lists every racing group member.
func (r Priorities) Pairs(ctx context.Context) ([]RescuePair, error) {
	rows, err := r.s.R().QueryContext(ctx, `SELECT download_id, group_id, replaced_by, created_at FROM rescue_pairs ORDER BY download_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RescuePair
	for rows.Next() {
		var p RescuePair
		var at int64
		if err := rows.Scan(&p.DownloadID, &p.Group, &p.ReplacedBy, &at); err != nil {
			return nil, err
		}
		p.CreatedAt = fromMS(at)
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeletePairs takes downloads out of their groups.
func (r Priorities) DeletePairs(ctx context.Context, downloads []int64) error {
	return r.s.execEach(ctx, `DELETE FROM rescue_pairs WHERE download_id = ?`, downloads)
}

// AddSearch records a rescue search and forgets those older than an hour.
func (r Priorities) AddSearch(ctx context.Context, s RescueSearch) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM rescue_searches WHERE at < ?`, ms(s.At.Add(-time.Hour))); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO rescue_searches (at, priority_id, item) VALUES (?, ?, ?)`, ms(s.At), s.Priority, s.Item)
		return err
	})
}

// Searches lists the rescue searches sent since a time.
func (r Priorities) Searches(ctx context.Context, since time.Time) ([]RescueSearch, error) {
	rows, err := r.s.R().QueryContext(ctx, `SELECT at, priority_id, item FROM rescue_searches WHERE at >= ? ORDER BY at`, ms(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RescueSearch
	for rows.Next() {
		var s RescueSearch
		var at int64
		if err := rows.Scan(&at, &s.Priority, &s.Item); err != nil {
			return nil, err
		}
		s.At = fromMS(at)
		out = append(out, s)
	}
	return out, rows.Err()
}
