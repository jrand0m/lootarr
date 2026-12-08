// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// QualityObject is one stored custom format or quality profile: its key,
// name and JSON document (the decide package's document shape).
type QualityObject struct {
	Key       string
	Name      string
	Doc       json.RawMessage
	Origin    QualityOrigin
	CreatedAt time.Time
	UpdatedAt time.Time
}

// QualityOrigin says which profile-provider module maintains an object; the
// zero value is an object the owner (or a migration) made.
type QualityOrigin struct {
	Module   string // module id; "" for owner-owned objects
	LocalKey string // the key in the module's declaration
	Hash     string // hash of the document last applied
}

// Managed reports whether a module maintains the object.
func (o QualityOrigin) Managed() bool { return o.Module != "" }

func (o QualityOrigin) columns() (origin string, module, key, hash any) {
	if !o.Managed() {
		return "db", nil, nil, nil
	}
	return "plugin", o.Module, o.LocalKey, o.Hash
}

// QualityTable names the two document tables.
type QualityTable string

const (
	TableFormats  QualityTable = "custom_formats"
	TableProfiles QualityTable = "quality_profiles"
)

// Quality is the repository of custom formats and profiles (writer: the
// profile service; migration writes through it too).
type Quality struct{ s *Store }

// Quality returns the custom format and profile repository.
func (s *Store) Quality() Quality { return Quality{s} }

// List returns every object of a table, sorted by key.
func (r Quality) List(ctx context.Context, t QualityTable) ([]QualityObject, error) {
	rows, err := r.s.R().QueryContext(ctx, "SELECT key, name, doc, origin_module, origin_key, origin_hash, created_at, updated_at FROM "+
		string(t)+" ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QualityObject
	for rows.Next() {
		var o QualityObject
		var doc string
		var module, key, hash sql.NullString
		var created, updated int64
		if err := rows.Scan(&o.Key, &o.Name, &doc, &module, &key, &hash, &created, &updated); err != nil {
			return nil, err
		}
		o.Doc, o.CreatedAt, o.UpdatedAt = json.RawMessage(doc), fromMS(created), fromMS(updated)
		o.Origin = QualityOrigin{Module: module.String, LocalKey: key.String, Hash: hash.String}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Save inserts or replaces an object with its origin, keeping its creation
// time.
func (r Quality) Save(ctx context.Context, t QualityTable, o QualityObject, now time.Time) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error { return saveQuality(ctx, tx, t, o, now) })
}

func saveQuality(ctx context.Context, tx *sql.Tx, t QualityTable, o QualityObject, now time.Time) error {
	origin, module, key, hash := o.Origin.columns()
	_, err := tx.ExecContext(ctx, "INSERT INTO "+string(t)+` (key, name, doc, origin, origin_module, origin_key, origin_hash, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET name = excluded.name, doc = excluded.doc, origin = excluded.origin,
			origin_module = excluded.origin_module, origin_key = excluded.origin_key, origin_hash = excluded.origin_hash,
			updated_at = excluded.updated_at`,
		o.Key, o.Name, string(o.Doc), origin, module, key, hash, ms(now), ms(now))
	return err
}

// QualityOp is one write of a batch: Save stores Object, otherwise the
// object with Key is deleted.
type QualityOp struct {
	Table  QualityTable
	Save   bool
	Object QualityObject
	Key    string
}

// Batch applies every op in one transaction, in order.
func (r Quality) Batch(ctx context.Context, ops []QualityOp, now time.Time) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, op := range ops {
			var err error
			if op.Save {
				err = saveQuality(ctx, tx, op.Table, op.Object, now)
			} else {
				_, err = tx.ExecContext(ctx, "DELETE FROM "+string(op.Table)+" WHERE key = ?", op.Key)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// ReassignProfile moves every series and movie using profile from onto to
// and returns how many moved.
func (r Quality) ReassignProfile(ctx context.Context, from, to string) (int, error) {
	var n int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"series", "movies"} {
			res, err := tx.ExecContext(ctx, "UPDATE "+table+" SET profile_key = ? WHERE profile_key = ?", to, from)
			if err != nil {
				return err
			}
			c, _ := res.RowsAffected()
			n += c
		}
		return nil
	})
	return int(n), err
}

// Delete removes an object; false when it did not exist.
func (r Quality) Delete(ctx context.Context, t QualityTable, key string) (bool, error) {
	var n int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM "+string(t)+" WHERE key = ?", key)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return n > 0, err
}

// ProfileUse counts the series, movies and artists using a profile key.
func (r Quality) ProfileUse(ctx context.Context, key string) (int, error) {
	var n int
	err := r.s.R().QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM series WHERE profile_key = ?)
		+ (SELECT COUNT(*) FROM movies WHERE profile_key = ?) + (SELECT COUNT(*) FROM artists WHERE profile_key = ?)`,
		key, key, key).Scan(&n)
	return n, err
}
