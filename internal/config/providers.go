// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"sort"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Config-as-code for profile providers and default profiles: an entry under
// profileProviders sets a provider module's settings (and applyUpdates);
// when present it wins over the settings saved from the web UI, which then
// shows them read-only. mediaKinds.<tv|movie>.defaultProfile names the
// profile new series and movies get.

// ProfileProvidersSection is the config section of provider entries.
const ProfileProvidersSection = "profileProviders"

// ProfileProvider is one provider entry.
type ProfileProvider struct {
	Key          domain.ObjectKey `json:"key"`
	Module       string           `json:"module"`
	ApplyUpdates string           `json:"applyUpdates"`
	Settings     plugin.Settings  `json:"settings"`
}

// ProfileProvider is the entry for a module: the first enabled entry (by
// key) whose type is the module id.
func (c *Config) ProfileProvider(module string) (ProfileProvider, bool) {
	if c == nil {
		return ProfileProvider{}, false
	}
	var keys []string
	for k := range c.ProfileProviders {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	for _, k := range keys {
		inst := c.ProfileProviders[domain.ObjectKey(k)]
		if inst.Type != module || !inst.Enabled {
			continue
		}
		settings := plugin.Settings{}
		apply := "ask"
		for sk, v := range inst.Settings {
			if sk == "applyUpdates" {
				apply, _ = v.(string)
				continue
			}
			settings[sk] = v
		}
		return ProfileProvider{Key: inst.Key, Module: module, ApplyUpdates: apply, Settings: settings}, true
	}
	return ProfileProvider{}, false
}

// DefaultProfile is the profile key the config file sets for new items of a
// kind; "" when it sets none.
func (c *Config) DefaultProfile(k domain.MediaKind) string {
	if c == nil {
		return ""
	}
	return c.DefaultProfiles[k]
}

func profileProvidersNode() *Node {
	return &Node{Kind: KindMap, Elem: &Node{Kind: KindInstance, Plugin: plugin.KindProfiles},
		Doc: "Settings of profile-provider plugins, one entry per plugin (name the entry after the plugin id); an entry here wins over the settings saved in the web UI and applies without asking."}
}

func defaultProfileField(k domain.MediaKind) Field {
	return Field{Name: "defaultProfile", Node: &Node{Kind: KindString,
		Doc: "Key of the quality profile new " + kindLabels[k] + " get when none is chosen; leave empty to use the setting from the web UI, else the built-in default."}}
}

func defaultProfiles(t tree) map[domain.MediaKind]string {
	out := map[domain.MediaKind]string{}
	for _, k := range []domain.MediaKind{domain.KindTV, domain.KindMovie} {
		kt, _ := t["mediaKinds"].(tree)[string(k)].(tree)
		if v, _ := kt["defaultProfile"].(string); v != "" {
			out[k] = v
		}
	}
	return out
}
