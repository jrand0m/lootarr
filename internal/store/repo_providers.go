// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// ProviderRow is the stored state of one profile-provider module.
type ProviderRow struct {
	ModuleID             string
	Settings             json.RawMessage // the owner's settings document
	ApplyUpdates         string          // ask | auto
	AppliedHash          string
	AppliedModuleVersion string
	AppliedDataVersion   string
	AppliedHostHash      string
	AppliedAt            time.Time         // zero when nothing was applied yet
	Pending              json.RawMessage   // the held plan, nil when none
	Detached             []string          // local keys no longer maintained
	Orphaned             map[string]string // local key → stored key, kept after uninstall
	Adopted              map[string]string // local key → key of an adopted owner object
	Error                string
	UpdatedAt            time.Time
}

// Providers is the repository of profile-provider state (writer: the
// provider service).
type Providers struct{ s *Store }

// Providers returns the profile-provider repository.
func (s *Store) Providers() Providers { return Providers{s} }

const providerCols = `module_id, settings, apply_updates, applied_hash, applied_module_version, applied_data_version,
	applied_host_hash, applied_at, pending, detached, orphaned, adopted, error, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanProvider(sc rowScanner) (ProviderRow, error) {
	var r ProviderRow
	var settings, detached, orphaned, adopted string
	var hash, mv, dv, hh, pending, errText sql.NullString
	var at sql.NullInt64
	var updated int64
	if err := sc.Scan(&r.ModuleID, &settings, &r.ApplyUpdates, &hash, &mv, &dv, &hh, &at, &pending, &detached, &orphaned,
		&adopted, &errText, &updated); err != nil {
		return r, err
	}
	r.Settings = json.RawMessage(settings)
	r.AppliedHash, r.AppliedModuleVersion, r.AppliedDataVersion, r.AppliedHostHash = hash.String, mv.String, dv.String, hh.String
	if at.Valid {
		r.AppliedAt = fromMS(at.Int64)
	}
	if pending.Valid {
		r.Pending = json.RawMessage(pending.String)
	}
	r.Error, r.UpdatedAt = errText.String, fromMS(updated)
	err := errors.Join(json.Unmarshal([]byte(detached), &r.Detached), json.Unmarshal([]byte(orphaned), &r.Orphaned),
		json.Unmarshal([]byte(adopted), &r.Adopted))
	return r, err
}

// Get returns one module's state; false when it has none.
func (r Providers) Get(ctx context.Context, moduleID string) (ProviderRow, bool, error) {
	row, err := scanProvider(r.s.R().QueryRowContext(ctx, "SELECT "+providerCols+" FROM profile_providers WHERE module_id = ?", moduleID))
	ok, err := found(err)
	return row, ok, err
}

// List returns every module's state, by id.
func (r Providers) List(ctx context.Context) ([]ProviderRow, error) {
	rows, err := r.s.R().QueryContext(ctx, "SELECT "+providerCols+" FROM profile_providers ORDER BY module_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProviderRow
	for rows.Next() {
		row, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// nullStr stores "" as NULL.
func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func jsonOr(v any, empty string) string {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return empty
	}
	return string(b)
}

// Save upserts a module's state.
func (r Providers) Save(ctx context.Context, p ProviderRow, now time.Time) error {
	settings := string(p.Settings)
	if settings == "" {
		settings = "{}"
	}
	if p.ApplyUpdates == "" {
		p.ApplyUpdates = "ask"
	}
	var at, pending any
	if !p.AppliedAt.IsZero() {
		at = ms(p.AppliedAt)
	}
	if len(p.Pending) > 0 {
		pending = string(p.Pending)
	}
	return r.s.exec(ctx, `INSERT INTO profile_providers (`+providerCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (module_id) DO UPDATE SET settings = excluded.settings, apply_updates = excluded.apply_updates,
			applied_hash = excluded.applied_hash, applied_module_version = excluded.applied_module_version,
			applied_data_version = excluded.applied_data_version, applied_host_hash = excluded.applied_host_hash,
			applied_at = excluded.applied_at, pending = excluded.pending, detached = excluded.detached,
			orphaned = excluded.orphaned, adopted = excluded.adopted, error = excluded.error, updated_at = excluded.updated_at`,
		p.ModuleID, settings, p.ApplyUpdates, nullStr(p.AppliedHash), nullStr(p.AppliedModuleVersion), nullStr(p.AppliedDataVersion),
		nullStr(p.AppliedHostHash), at, pending, jsonOr(p.Detached, "[]"), jsonOr(p.Orphaned, "{}"), jsonOr(p.Adopted, "{}"),
		nullStr(p.Error), ms(now))
}
