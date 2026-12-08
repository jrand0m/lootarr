// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"

	"github.com/jrand0m/lootarr/internal/catalogue"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/mcp"
	"github.com/jrand0m/lootarr/internal/modules"
)

// mcpPlugins answers list_plugins from the registry, the module store, the
// config and the cached catalogue.
type mcpPlugins struct{ a *App }

func (p mcpPlugins) PluginList() []mcp.PluginInfo {
	cfg := p.a.d.Config()
	mods := map[string]modules.Info{}
	if list, err := p.a.Plugins.List(); err == nil {
		for _, m := range list {
			mods[m.ID] = m.Info
		}
	}
	offers := p.a.Plugins.CachedOffers()
	out := []mcp.PluginInfo{}
	seen := map[string]bool{}
	for _, m := range p.a.d.Plugins.List("") {
		info := mcp.PluginInfo{ID: m.ID, Name: m.Name, Kind: string(m.Kind), Version: m.Version, Delivery: m.Delivery}
		if mod, ok := mods[m.ID]; ok {
			withModule(&info, mod)
		}
		out = append(out, finish(info, cfg, offers))
		seen[m.ID] = true
	}
	for id, mod := range mods { // modules not registered (failed, unloaded)
		if !seen[id] {
			info := mcp.PluginInfo{ID: id, Name: mod.Manifest.Name, Kind: mod.Kind, Version: mod.Version, Delivery: "module"}
			withModule(&info, mod)
			out = append(out, finish(info, cfg, offers))
		}
	}
	return out
}

func withModule(info *mcp.PluginInfo, mod modules.Info) {
	info.Delivery, info.Status, info.Error = "module", string(mod.Status), mod.Error
	info.Hosts, info.Secrets = mod.Manifest.Permissions.HTTP.Hosts, mod.Manifest.Permissions.Secrets
}

func finish(info mcp.PluginInfo, cfg *config.Config, offers map[string]catalogue.Offer) mcp.PluginInfo {
	info.Instances = []string{}
	for _, r := range usedBy(cfg, info.ID) {
		info.Instances = append(info.Instances, r.Section+"."+r.Key)
	}
	if o, ok := offers[info.ID]; ok && (o.State == catalogue.StateUpdate || o.State == catalogue.StateNeedsApproval) {
		info.Update = o.Entry.Version
	}
	return info
}

// mcpProviders answers list_profile_providers from the provider service.
type mcpProviders struct{ a *App }

func (p mcpProviders) ProviderList(ctx context.Context) ([]mcp.ProviderInfo, error) {
	views, err := p.a.Providers.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]mcp.ProviderInfo, 0, len(views))
	for _, v := range views {
		out = append(out, mcp.ProviderInfo{ID: v.ID, Name: v.Name, Version: v.Version, DataVersion: v.DataVersion,
			SettingsOrigin: v.SettingsOrigin, State: v.State, Error: v.Error, Waiting: v.Waiting, Formats: v.Formats, Profiles: v.Profiles})
	}
	return out, nil
}
