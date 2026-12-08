// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"cmp"
	"context"
	"errors"
	"io"

	"github.com/jrand0m/lootarr/internal/catalogue"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/modules"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/providers"
	"github.com/jrand0m/lootarr/internal/tv"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// providerModules adapts the module store and the plugin registry to the
// provider service: installed modules of kind profiles, and a running
// instance of one built by the registry (so updates hot-swap it).
type providerModules struct{ a *App }

func (m providerModules) Providers() []providers.Module {
	if m.a.d.Modules == nil {
		return nil
	}
	var out []providers.Module
	for _, info := range m.a.d.Modules.List() {
		if info.Kind != abi.KindProfiles {
			continue
		}
		out = append(out, providers.Module{ID: info.ID, Name: cmp.Or(info.Manifest.Name, info.ID), Version: info.Version,
			Schema: info.Manifest.Settings, Active: info.Status == modules.StatusActive})
	}
	return out
}

var errNotProvider = errors.New("not a profile-provider plugin")

func (m providerModules) Open(id string) (plugin.ProfileProvider, func(), error) {
	reg, ok := m.a.d.Plugins.Get(id)
	if !ok || reg.Manifest.Kind != plugin.KindProfiles {
		return nil, nil, errNotProvider
	}
	inst, err := reg.New(plugin.Instance{Key: "provider", PluginID: id})
	if err != nil {
		return nil, nil, err
	}
	p, ok := inst.(plugin.ProfileProvider)
	if !ok {
		return nil, nil, errNotProvider
	}
	closeFn := func() {}
	if c, ok := inst.(io.Closer); ok {
		closeFn = func() { _ = c.Close() }
	}
	return p, closeFn, nil
}

// moduleName names a module for the managed lock.
func (a *App) moduleName(id string) string {
	if a.d.Modules == nil {
		return id
	}
	if info, ok := a.d.Modules.Get(id); ok {
		return cmp.Or(info.Manifest.Name, id)
	}
	return id
}

// newProviders builds the profile-provider service.
func (a *App) newProviders() {
	a.Providers = providers.New(providers.Deps{Modules: providerModules{a}, Profiles: a.Profiles, Repo: a.d.Store.Providers(),
		Config: a.d.Config, Log: a.d.Log, Catalogue: a.providerCatalogue, Prefs: a.d.Store.Settings(),
		UIInstall: func() bool { return a.d.Config().Plugins.UIInstall }, Reassign: a.reassignProfile})
}

// providerCatalogue lists the profile providers the catalogue offers to
// install (the cached copy is refreshed only when stale).
func (a *App) providerCatalogue(ctx context.Context) []providers.CatalogueOffer {
	if a.Plugins == nil {
		return nil
	}
	var out []providers.CatalogueOffer
	for _, o := range a.Plugins.Catalogue(ctx, false).Offers {
		if e := o.Entry; e.Kind == abi.KindProfiles && o.State == catalogue.StateAvailable {
			out = append(out, providers.CatalogueOffer{ID: e.ID, Name: e.Name, Description: e.Description, Version: e.Version, Permissions: e.Permissions})
		}
	}
	return out
}

// providerEvent regenerates a profile provider after its module changed.
func (a *App) providerEvent(ctx context.Context, ev domain.Event) {
	c, ok := ev.Data.(PluginChange)
	if !ok {
		return
	}
	if err := a.Providers.OnModuleChanged(ctx, c.ID, c.Action); err != nil {
		a.d.Log.Warn("profile provider after a plugin change", "plugin", c.ID, "action", c.Action, "err", err)
	}
}

// providersOnConfig applies config-managed provider settings in the
// background once the pipeline runs (Start checks them before that).
func (a *App) providersOnConfig() {
	a.modesMu.Lock()
	ctx := a.ctx
	a.modesMu.Unlock()
	if ctx == nil || ctx.Err() != nil {
		return
	}
	a.goRun(func() { a.Providers.OnConfigApplied(ctx) })
}

// reassignProfile moves every series and movie using profile from onto to,
// through the movie and TV services (the writers of items).
func (a *App) reassignProfile(ctx context.Context, from, to string) (int, error) {
	var ids []int64
	if err := a.Movies.Each(ctx, func(m domain.Movie) error {
		if m.ProfileKey == from {
			ids = append(ids, m.ID)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if _, err := a.Movies.Update(ctx, id, movies.Patch{ProfileKey: &to}); err != nil {
			return n, err
		}
		n++
	}
	ids = ids[:0]
	if err := a.TV.EachSeries(ctx, func(s domain.Series) error {
		if s.ProfileKey == from {
			ids = append(ids, s.ID)
		}
		return nil
	}); err != nil {
		return n, err
	}
	for _, id := range ids {
		if _, err := a.TV.Update(ctx, id, tv.Patch{ProfileKey: &to}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
