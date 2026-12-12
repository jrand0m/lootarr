// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/gen"
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
	"github.com/jrand0m/lootarr/sdk/go/plugintest"
)

// manifest.json is generated from the data: it must be up to date.
func TestManifestIsUpToDate(t *testing.T) {
	d, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := gen.JSON(gen.Build(d.cat, d.tiers))
	if !bytes.Equal(manifestJSON, want) {
		t.Fatal("manifest.json is out of date: run go generate in plugins/direct-play-profiles")
	}
	m := manifest()
	if m.ID != gen.ID || m.Kind != abi.KindProfiles || len(m.Permissions.HTTP.Hosts) != 0 || len(m.Permissions.Secrets) != 0 {
		t.Fatalf("%+v", m)
	}
	if len(m.Settings.Fields) != 60 || len(m.Settings.Groups) != 4 {
		t.Fatalf("%d fields, %d groups", len(m.Settings.Fields), len(m.Settings.Groups))
	}
	devs := m.Settings.Fields[4]
	if devs.Type != abi.TypeListEnum || !devs.Options[0].Exclusive || devs.Options[0].Value != "any" || len(devs.Options) != len(d.cat.Devices) {
		t.Fatalf("devices field %+v", devs.Options[:2])
	}
	groups := []string{}
	for _, o := range devs.Options {
		if len(groups) == 0 || groups[len(groups)-1] != o.Group {
			groups = append(groups, o.Group)
		}
	}
	if !slices.Equal(groups, []string{"Any device", "Apple", "Amazon", "Google", "Roku", "Nvidia", "Other boxes", "Consoles", "TVs", "Phones and tablets", "Browsers"}) {
		t.Fatalf("family order %v", groups)
	}
	if sz := m.Settings.Fields[10]; sz.MinItems != 1 || len(sz.Options) != 4 {
		t.Fatalf("sizes %+v", sz)
	}
}

func TestRetiredDevicesAreLabelled(t *testing.T) {
	d, _ := loaded()
	cat := d.cat
	cat.Devices = append([]catalogue.Device(nil), cat.Devices...)
	cat.Devices[1].Status = "retired"
	m := gen.Build(cat, d.tiers)
	for _, o := range m.Settings.Fields[1].Options {
		if o.Value == cat.Devices[1].ID && o.Label != cat.Devices[1].Label+" (retired)" {
			t.Fatalf("%q", o.Label)
		}
	}
}

func TestModuleServesDescribeAndGenerate(t *testing.T) {
	h := plugintest.New(plugintest.Host{})
	plugin.ServeProfiles(provider{})
	desc, err := h.Describe()
	if err != nil || desc.DataVersion == "" || len(desc.Onboarding.Steps) != 5 || desc.Onboarding.Steps[1].Fields[0] != "g1Devices" {
		t.Fatalf("%+v %v", desc, err)
	}
	var host abi.HostModel
	b, _ := os.ReadFile("testdata/host.json")
	_ = json.Unmarshal(b, &host)
	decl, _, err := h.Generate(abi.GenerateRequest{Settings: map[string]any{"g1Devices": []any{"any"}, "g1Sizes": []any{"medium"}}, Host: host})
	if err != nil || len(decl.Profiles) != 1 || decl.Profiles[0].Name != "Medium · My devices" {
		t.Fatalf("%+v %v", decl.Profiles, err)
	}
	_, _, err = h.Generate(abi.GenerateRequest{Settings: map[string]any{"g1Devices": []any{"any"}, "g1Sizes": []any{}}, Host: host})
	if plugin.ClassOf(err) != abi.ClassConfig {
		t.Fatalf("missing sizes: %v", err)
	}
	_, _, err = h.Generate(abi.GenerateRequest{Settings: map[string]any{"g1Devices": []any{"toaster"}, "g1Sizes": []any{"low"}}, Host: host})
	if plugin.ClassOf(err) != abi.ClassConfig {
		t.Fatalf("unknown device: %v", err)
	}
}

// Onboarding says each thing once: a step's title and description are not
// repeated by the label or help of its fields.
func TestOnboardingTextsDoNotRepeat(t *testing.T) {
	m := manifest()
	byKey := map[string]abi.Field{}
	for _, f := range m.Settings.Fields {
		byKey[f.Key] = f
	}
	for _, st := range onboarding.Steps {
		for _, k := range st.Fields {
			f := byKey[k]
			if f.Label == st.Title || (f.Description != "" && f.Description == st.Description) {
				t.Errorf("step %q repeats field %s (%q)", st.Title, k, f.Label)
			}
		}
	}
}

// The host takes at most five steps of at most four fields.
func TestOnboardingFitsTheHostLimits(t *testing.T) {
	if len(onboarding.Steps) > 5 {
		t.Fatalf("%d steps", len(onboarding.Steps))
	}
	for _, st := range onboarding.Steps {
		if len(st.Fields) > 4 {
			t.Errorf("step %q has %d fields", st.Title, len(st.Fields))
		}
	}
}
