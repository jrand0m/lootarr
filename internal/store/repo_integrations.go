// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// StoredIntegration is a download client, notifier, media server or
// metadata provider added from the web UI. Secrets hold the plain values of
// secret settings (text, or a list such as service URLs); they are sealed
// at rest.
type StoredIntegration struct {
	Section   string // downloadClients | notifications | mediaServers | metadata
	Key       domain.ObjectKey
	PluginID  string
	Name      string
	Enabled   bool
	Settings  map[string]any
	Secrets   map[string]any
	UpdatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Integrations is the repository of integrations added from the web UI
// (writer: integrations).
type Integrations struct{ s *Store }

// Integrations returns the stored integration repository.
func (s *Store) Integrations() Integrations { return Integrations{s} }

const integrationCols = "section, key, plugin_id, name, enabled, settings, secrets, updated_by, created_at, updated_at"

// List returns the stored integrations of a section ("" for all), sorted by
// section and key.
func (r Integrations) List(ctx context.Context, section string) ([]StoredIntegration, error) {
	return queryAll(ctx, r.s.R(), r.scan, "SELECT "+integrationCols+" FROM integration_instances WHERE ? = '' OR section = ? ORDER BY section, key", section, section)
}

// Get returns one stored integration.
func (r Integrations) Get(ctx context.Context, section string, key domain.ObjectKey) (StoredIntegration, bool, error) {
	return queryOne(ctx, r.s.R(), r.scan, "SELECT "+integrationCols+" FROM integration_instances WHERE section = ? AND key = ?", section, key)
}

func (r Integrations) scan(sc scanner) (StoredIntegration, error) {
	var m StoredIntegration
	var settings, secrets string
	var created, updated int64
	if err := sc.Scan(&m.Section, &m.Key, &m.PluginID, &m.Name, &m.Enabled, &settings, &secrets, &m.UpdatedBy, &created, &updated); err != nil {
		return m, err
	}
	m.CreatedAt, m.UpdatedAt = fromMS(created), fromMS(updated)
	if err := json.Unmarshal([]byte(settings), &m.Settings); err != nil {
		return m, err
	}
	plain, err := r.s.openSecrets(secrets)
	if err != nil {
		return m, err
	}
	m.Secrets = make(map[string]any, len(plain))
	for k, v := range plain {
		var val any
		if err := json.Unmarshal([]byte(v), &val); err != nil {
			return m, err
		}
		m.Secrets[k] = val
	}
	return m, nil
}

// Save inserts or replaces a stored integration (idempotent); CreatedAt is
// kept on update.
func (r Integrations) Save(ctx context.Context, m StoredIntegration, now time.Time) error {
	plain := make(map[string]string, len(m.Secrets))
	for k, v := range m.Secrets {
		plain[k] = jsonText(v)
	}
	sealed, err := r.s.sealSecrets(plain)
	if err != nil {
		return err
	}
	if m.Settings == nil {
		m.Settings = map[string]any{}
	}
	if m.UpdatedBy == "" {
		m.UpdatedBy = "user"
	}
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO integration_instances (`+integrationCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (section, key) DO UPDATE SET plugin_id = excluded.plugin_id, name = excluded.name, enabled = excluded.enabled,
			settings = excluded.settings, secrets = excluded.secrets, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
			m.Section, m.Key, m.PluginID, m.Name, m.Enabled, jsonText(m.Settings), sealed, m.UpdatedBy, ms(now), ms(now))
		return err
	})
}

// Delete removes a stored integration; it reports whether one existed.
func (r Integrations) Delete(ctx context.Context, section string, key domain.ObjectKey) (bool, error) {
	var n int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM integration_instances WHERE section = ? AND key = ?", section, key)
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return n > 0, err
}
