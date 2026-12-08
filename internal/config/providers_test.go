// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func providerRegistry(t *testing.T) *plugin.Registry {
	t.Helper()
	reg := testRegistry(t)
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return nil, nil }, Manifest: plugin.Manifest{
		ID: "directplayprofiles", Kind: plugin.KindProfiles, APIVersion: plugin.APIVersion, Name: "Direct-play profiles", Delivery: "module",
		Settings: []plugin.Field{
			{Key: "g1Name", Type: plugin.FieldText, Default: "My devices"},
			{Key: "g1Devices", Type: plugin.FieldList, Options: []string{"any", "ps5"}, Check: func(s string) error {
				if s != "any" && s != "ps5" {
					return fmt.Errorf("must be one of the listed options")
				}
				return nil
			}},
			{Key: "g1Receiver", Type: plugin.FieldBool},
		},
	}})
	return reg
}

func loadYAML(t *testing.T, reg *plugin.Registry, yml string) (*Config, error) {
	t.Helper()
	return LoadFrom(Source{Kind: SourceFile, Path: "/c.yml"}, Inputs{ReadFile: func(string) ([]byte, error) { return []byte(yml), nil }}, reg)
}

func TestProfileProvidersSection(t *testing.T) {
	reg := providerRegistry(t)
	cfg, err := loadYAML(t, reg, `profileProviders:
  directplayprofiles:
    type: directplayprofiles
    applyUpdates: auto
    g1Devices: [ps5]
    g1Receiver: true
`)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := cfg.ProfileProvider("directplayprofiles")
	if !ok || p.ApplyUpdates != "auto" || p.Key != "directplayprofiles" || fmt.Sprint(p.Settings["g1Devices"]) != "[ps5]" || p.Settings["g1Receiver"] != true {
		t.Fatalf("%+v %v", p, ok)
	}
	if _, has := p.Settings["applyUpdates"]; has {
		t.Error("applyUpdates is not a module setting")
	}
	if m := cfg.ManagedBy("profileProviders.directplayprofiles.g1Devices"); m == nil {
		t.Error("config settings are managed")
	}
	if _, ok := cfg.ProfileProvider("other"); ok {
		t.Error("no entry for another module")
	}
	if _, err := loadYAML(t, reg, "profileProviders:\n  x:\n    type: directplayprofiles\n    g1Devices: [xbox]\n"); err == nil ||
		!strings.Contains(err.Error(), "g1Devices") {
		t.Fatalf("option outside the list accepted: %v", err)
	}
	if _, err := loadYAML(t, reg, "profileProviders:\n  x:\n    type: directplayprofiles\n    applyUpdates: sometimes\n"); err == nil {
		t.Fatal("bad applyUpdates accepted")
	}
	off, _ := loadYAML(t, reg, "profileProviders:\n  x:\n    type: directplayprofiles\n    enabled: false\n")
	if _, ok := off.ProfileProvider("directplayprofiles"); ok {
		t.Error("a disabled entry does not apply")
	}
	def, _ := loadYAML(t, reg, "profileProviders:\n  x:\n    type: directplayprofiles\n")
	if p, _ := def.ProfileProvider("directplayprofiles"); p.ApplyUpdates != "ask" {
		t.Errorf("default applyUpdates %q", p.ApplyUpdates)
	}
}

func TestDefaultProfileConfig(t *testing.T) {
	cfg, err := loadYAML(t, providerRegistry(t), "mediaKinds:\n  movie:\n    defaultProfile: mediummine\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultProfile(domain.KindMovie) != "mediummine" || cfg.DefaultProfile(domain.KindTV) != "" || (*Config)(nil).DefaultProfile(domain.KindTV) != "" {
		t.Fatalf("%+v", cfg.DefaultProfiles)
	}
	if cfg.ManagedBy("mediaKinds.movie.defaultProfile") == nil {
		t.Error("managed marker")
	}
	if _, err := loadYAML(t, providerRegistry(t), "mediaKinds:\n  music:\n    defaultProfile: x\n"); err == nil {
		t.Error("music has no default-profile setting")
	}
}

func TestProfileProviderEntryRules(t *testing.T) {
	reg := providerRegistry(t)
	if _, err := loadYAML(t, reg, "profileProviders:\n  x:\n    g1Receiver: true\n"); err == nil {
		t.Fatal("an entry without type")
	}
	if _, err := loadYAML(t, reg, "profileProviders:\n  x:\n    type: directplayprofiles\n    queryLimit: 3\n"); err == nil {
		t.Fatal("indexer fields do not apply to providers")
	}
	cfg, err := loadYAML(t, reg, "indexers:\n  t:\n    type: torznab\n    url: http://x.example\n    queryLimit: 3\n")
	if err != nil || cfg.Instances["indexers"]["t"].Settings["queryLimit"] == nil {
		t.Fatalf("indexers keep their fields: %v", err)
	}
}
