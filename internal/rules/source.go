// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import "github.com/jrand0m/lootarr/internal/store"

// ModeSource is where a rule's effective mode comes from.
type ModeSource string

// Sources, in precedence order.
const (
	SourceConfig    ModeSource = "config"     // the config sets automation.rules.<id>.mode
	SourceStored    ModeSource = "stored"     // chosen for this rule in the web UI
	SourceStoredAll ModeSource = "stored-all" // chosen for every rule by a migration
	SourceDefault   ModeSource = "default"    // the rule's own default
)

// SourceOf names the source of a rule's mode (pure): cfg maps rule id → the
// config's mode, overrides maps "scope:name" → stored mode.
func SourceOf(id string, cfg map[string]string, overrides map[string]string) ModeSource {
	if _, ok := cfg[id]; ok {
		return SourceConfig
	}
	if _, ok := overrides[store.ScopeRule+":"+id]; ok {
		return SourceStored
	}
	if _, ok := overrides[store.ScopeRule+":*"]; ok {
		return SourceStoredAll
	}
	return SourceDefault
}
