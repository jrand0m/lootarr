// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIntegrationTableArrivesOnAnExistingDatabase(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	db, err := openDB(filepath.Join(dir, DBFile), false, 1)
	must(t, err)
	defer db.Close()
	all, err := loadMigrations(migrationFS)
	must(t, err)
	i := slices.IndexFunc(all, func(m migration) bool { return m.version == 510 })
	if i < 0 {
		t.Fatal("no migration 0510")
	}
	must(t, applyMigrations(ctx, db, all[:i], "", filepath.Join(dir, "b"), Progress{}))
	_, err = db.ExecContext(ctx, `INSERT INTO indexer_instances (key, plugin_id, created_at, updated_at) VALUES ('old', 'torznab', 0, 0)`)
	must(t, err)
	must(t, applyMigrations(ctx, db, all, "", filepath.Join(dir, "b"), Progress{}))
	var n int
	must(t, db.QueryRowContext(ctx, "SELECT count(*) FROM indexer_instances").Scan(&n))
	if n != 1 {
		t.Fatal("indexers lost")
	}
	_, err = db.ExecContext(ctx, `INSERT INTO integration_instances (section, key, plugin_id, created_at, updated_at) VALUES ('indexers', 'x', 'p', 0, 0)`)
	if err == nil {
		t.Fatal("a section outside the four was accepted")
	}
}

func TestStoredIntegrationsRoundTripWithSealedSecrets(t *testing.T) {
	s := open(t, t.TempDir())
	ctx := context.Background()
	r := s.Integrations()
	t0 := time.UnixMilli(1_700_000_000_000).UTC()
	qbit := StoredIntegration{Section: "downloadClients", Key: "qbit", PluginID: "qbittorrent", Name: "Qbit", Enabled: true,
		Settings: map[string]any{"url": "http://q", "categories": map[string]any{"tv": "tv"}},
		Secrets:  map[string]any{"password": "hunter2"}}
	phone := StoredIntegration{Section: "notifications", Key: "phone", PluginID: "native", Enabled: true,
		Secrets: map[string]any{"urls": []any{"ntfy://user:pw@h/t"}}}
	must(t, r.Save(ctx, qbit, t0))
	must(t, r.Save(ctx, phone, t0))
	var raw string
	must(t, s.R().QueryRowContext(ctx, "SELECT secrets FROM integration_instances WHERE key = 'phone'").Scan(&raw))
	if strings.Contains(raw, "ntfy") || !strings.Contains(raw, `"v1:`) {
		t.Fatalf("secret not sealed: %s", raw)
	}
	first, _, err := r.Get(ctx, "downloadClients", "qbit")
	if err != nil || !reflect.DeepEqual(first.Settings, qbit.Settings) || first.UpdatedBy != "user" {
		t.Fatalf("%+v %v", first, err)
	}
	qbit.Enabled, qbit.Settings, qbit.UpdatedBy = false, nil, "migration"
	must(t, r.Save(ctx, qbit, t0.Add(time.Hour)))
	got, ok, err := r.Get(ctx, "downloadClients", "qbit")
	if err != nil || !ok || got.Enabled || got.Secrets["password"] != "hunter2" || got.Settings == nil || len(got.Settings) != 0 ||
		!got.CreatedAt.Equal(t0) || !got.UpdatedAt.Equal(t0.Add(time.Hour)) || got.UpdatedBy != "migration" {
		t.Fatalf("%+v %v", got, err)
	}
	p, _, _ := r.Get(ctx, "notifications", "phone")
	if !reflect.DeepEqual(p.Secrets["urls"], []any{"ntfy://user:pw@h/t"}) {
		t.Fatalf("%#v", p.Secrets)
	}
	if _, ok, err := r.Get(ctx, "notifications", "qbit"); ok || err != nil {
		t.Fatal("found in another section", err)
	}
	all, err := r.List(ctx, "")
	must(t, err)
	one, _ := r.List(ctx, "notifications")
	if len(all) != 2 || all[0].Key != "qbit" || len(one) != 1 || one[0].Key != "phone" {
		t.Fatalf("%v %v", all, one)
	}
	if ok, _ := r.Delete(ctx, "downloadClients", "qbit"); !ok {
		t.Error("not deleted")
	}
	if ok, _ := r.Delete(ctx, "downloadClients", "qbit"); ok {
		t.Error("deleted twice")
	}
}
