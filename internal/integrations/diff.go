// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"reflect"
	"sort"

	"github.com/jrand0m/lootarr/internal/store"
)

// Diff names what changed between two versions of a stored integration:
// the name, the plugin and each setting, secrets by name only. Enabling or
// disabling is not a field (pure).
func Diff(old, next store.StoredIntegration) []string {
	var out []string
	if old.Name != next.Name {
		out = append(out, "name")
	}
	if old.PluginID != next.PluginID {
		out = append(out, "plugin")
	}
	out = append(out, changedKeys(old.Settings, next.Settings)...)
	out = append(out, changedKeys(old.Secrets, next.Secrets)...)
	sort.Strings(out)
	return out
}

func changedKeys(a, b map[string]any) []string {
	var out []string
	for k, v := range a {
		if w, ok := b[k]; !ok || !reflect.DeepEqual(v, w) {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}
