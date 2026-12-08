// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package migrate

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/config"
)

// ConfiguredSource is a source named in the config (migration.sources), as
// the web flow lists it: name, app, address and where each is set. It has no
// field for the key, so no answer can carry it.
type ConfiguredSource struct {
	Name      string        `json:"name"`
	App       App           `json:"app"`
	URL       string        `json:"url"`
	ManagedBy SourceManaged `json:"managedBy"`
}

// SourceManaged says which config key and source set a configured source's
// address and key.
type SourceManaged struct {
	URL    *config.Managed `json:"url,omitempty"`
	APIKey *config.Managed `json:"apiKey,omitempty"`
}

// ErrUnknownSource refuses a source name the config does not have.
var ErrUnknownSource = errors.New("no migration source by that name in the config")

// sourceKey is the config key of one field of a configured source.
func sourceKey(name, field string) string { return "migration.sources." + name + "." + field }

// ConfiguredSources lists the config's migration sources by name; entries
// the migration cannot read are left out (the config validates them).
func ConfiguredSources(cfg *config.Config) []ConfiguredSource {
	out := []ConfiguredSource{}
	for _, name := range sourceNames(cfg) {
		ep, err := ConfiguredEndpoint(cfg, name)
		if err != nil {
			continue
		}
		out = append(out, ConfiguredSource{Name: name, App: ep.App, URL: ep.URL.String(), ManagedBy: SourceManaged{
			URL: cfg.ManagedBy(sourceKey(name, "url")), APIKey: cfg.ManagedBy(sourceKey(name, "apiKey"))}})
	}
	return out
}

func sourceNames(cfg *config.Config) []string {
	if cfg == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(cfg.MigrationSources))
}

// ConfiguredEndpoint parses the named config source into an endpoint with
// its key.
func ConfiguredEndpoint(cfg *config.Config, name string) (Endpoint, error) {
	var s config.MigrationSource
	ok := false
	if cfg != nil {
		s, ok = cfg.MigrationSources[name]
	}
	if !ok {
		known := "none"
		if names := sourceNames(cfg); len(names) > 0 {
			known = strings.Join(names, ", ")
		}
		return Endpoint{}, fmt.Errorf("%w: %q (configured: %s)", ErrUnknownSource, name, known)
	}
	return ParseEndpoint(s.Type, s.URL, NewSecret(s.APIKey.Value()))
}

// resolveSource turns one request source into an endpoint: a configured
// source by name, or one typed in full. needKey asks a typed source for its
// key (runs); a check may go without.
func resolveSource(cfg *config.Config, b sourceBody, needKey bool) (Endpoint, error) {
	if b.Source != "" {
		if b.App != "" || b.URL != "" || !b.APIKey.Empty() {
			return Endpoint{}, errors.New("give either a configured source name or app, url and apiKey, not both")
		}
		return ConfiguredEndpoint(cfg, b.Source)
	}
	if needKey {
		return ParseEndpoint(b.App, b.URL, b.APIKey)
	}
	return ParseTarget(b.App, b.URL, b.APIKey)
}
