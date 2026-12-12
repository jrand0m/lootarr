// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"net/http"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/configview"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/integrations"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// maxCounted bounds the downloads counted for one client.
const maxCounted = 10000

// newIntegrations builds the settings service of the download clients,
// notifiers, media servers and metadata providers added in the web UI and
// loads them.
func (a *App) newIntegrations(ctx context.Context) error {
	d, plain := a.d, a.plainHTTP()
	a.Integrations = integrations.New(integrations.Deps{
		Repo: d.Store.Integrations(), Plugins: d.Plugins, Config: d.Config, Health: d.Health, Running: a.Instances.All,
		Probe: func(ctx context.Context, k plugin.Kind, inst config.Instance) error {
			return a.Instances.Probe(ctx, k, inst, plain)
		},
		Test: a.Instances.Test, InUse: a.downloadsOn, Pub: d.Bus,
		Apply: func() { a.applyInstances(a.d.Config()) }, Log: d.Log,
	})
	return a.Integrations.Load(ctx)
}

// plainHTTP is the shared outbound client when it offers a plain Do, else a
// client of its own with a generous timeout.
func (a *App) plainHTTP() plugin.HTTPDoer {
	if doer, ok := a.d.HTTP.(plugin.HTTPDoer); ok {
		return doer
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// EffectiveConfig is the config with the integrations added in the web UI:
// what runs. The config file wins on a shared key.
func (a *App) EffectiveConfig() *config.Config {
	cfg := a.d.Config()
	if a.Integrations == nil {
		return cfg
	}
	return a.Integrations.Merged(cfg)
}

// ExportConfig is what the config export writes: the config plus every
// object defined in the web UI (integrations and indexers), so a setup made
// in the UI can move into a config file.
func (a *App) ExportConfig() *config.Config {
	entries := a.Integrations.Entries()
	entries = append(entries, a.IndexerAdmin.Entries()...)
	out, _ := a.d.Config().WithEntries(entries)
	return out
}

// downloadsOn counts the live (not imported, not removed) downloads of a
// download client.
func (a *App) downloadsOn(ctx context.Context, client domain.ObjectKey) (int, error) {
	list, _, err := a.d.Store.Queue().ListFiltered(ctx, store.QueueFilter{Downloader: client}, 0, maxCounted)
	return len(list), err
}

// mountConfigView serves the config source, its last apply and the naming
// examples.
func (a *App) mountConfigView(m api.Mounter) {
	configview.New(configview.Deps{Config: a.d.Config, History: a.d.Store.History(), Mode: a.mode,
		RuleMode: func(id string) string { mode, _ := a.Rules.Mode(id); return string(mode) }}).Mount(m)
}
