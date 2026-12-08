// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"testing"
)

type fakePlugins struct{}

func (fakePlugins) PluginList() []PluginInfo {
	return []PluginInfo{
		{ID: "qbittorrent", Name: "qBittorrent", Kind: "downloader", Version: "1.0.0", Delivery: "builtin", Instances: []string{}},
		{ID: "transmission", Name: "Transmission", Kind: "downloader", Version: "1.0.0", Delivery: "module", Status: "active",
			Hosts: []string{"$setting:url"}, Secrets: []string{"password"}, Instances: []string{"downloadClients.tr"}, Update: "1.1.0"},
	}
}

func TestListPlugins(t *testing.T) {
	h := newHarness(t)
	out := h.ok(t, "list_plugins", map[string]any{}, "2 plugins", "transmission", "1.1.0")
	if list, _ := out.Data["plugins"].([]any); len(list) != 2 {
		t.Fatalf("plugins %v", out.Data)
	}
	if tool := h.s.byName["list_plugins"]; tool.Write || tool.Destructive {
		t.Fatal("list_plugins must be read-only")
	}
	if New(Deps{Config: h.cfg.Load}).byName["list_plugins"] != nil {
		t.Fatal("no plugin source, no tool")
	}
}

type fakeProviders struct{}

func (fakeProviders) ProviderList(context.Context) ([]ProviderInfo, error) {
	return []ProviderInfo{{ID: "directplayprofiles", Name: "Direct-play profiles", Version: "1.0.0", SettingsOrigin: "db", State: "changesWaiting", Waiting: 2, Formats: 8, Profiles: 2}}, nil
}

type nilProviders struct{}

func (nilProviders) ProviderList(context.Context) ([]ProviderInfo, error) { return nil, nil }

func TestListProfileProviders(t *testing.T) {
	h := newHarness(t)
	out := h.ok(t, "list_profile_providers", map[string]any{}, "1 profile providers", "changesWaiting")
	if list, _ := out.Data["providers"].([]any); len(list) != 1 {
		t.Fatalf("%v", out.Data)
	}
	if tool := h.s.byName["list_profile_providers"]; tool.Write || tool.Destructive {
		t.Fatal("read-only")
	}
	if New(Deps{Config: h.cfg.Load}).byName["list_profile_providers"] != nil {
		t.Fatal("no source, no tool")
	}
	s := New(Deps{Config: h.cfg.Load, ProfileProviders: nilProviders{}})
	if r, err := s.listProviders(context.Background(), struct{}{}); err != nil || len(r.Data.(ProvidersOut).Providers) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
