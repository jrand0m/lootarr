// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package gen builds the module's plugin.json from the device data, so
// adding a device or a family is a data-only change: run go generate and the
// settings form offers it.
package gen

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/generator"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Identity of the module.
const (
	ID      = "directplayprofiles"
	Name    = "Direct-play profiles"
	Version = "1.1.0"
)

// Build returns the manifest for the data.
func Build(cat catalogue.Catalogue, tiers catalogue.Tiers) abi.Manifest {
	m := abi.Manifest{ID: ID, Name: Name, Version: Version, Kind: abi.KindProfiles, ABIVersion: abi.Version,
		Description: "Creates and maintains quality profiles that only grab files your devices play directly, in the sizes you choose.",
		Author:      "lootarr", License: "PolyForm-Strict-1.0.0", Homepage: "https://github.com/jrand0m/lootarr"}
	devices := deviceOptions(cat)
	sizes := make([]abi.Option, 0, len(tiers.Tiers))
	for _, t := range tiers.Tiers {
		sizes = append(sizes, abi.Option{Value: t.ID, Label: t.Label + ": " + t.Text})
	}
	maxName := 40
	for n := 1; n <= generator.MaxGroups; n++ {
		def := []any{}
		if n == 1 {
			def = []any{"any"}
		}
		fields := []abi.Field{
			{Key: generator.NameKey(n), Type: abi.TypeString, Label: "Name", Description: "Shown in the names of the profiles and rules this group makes.",
				Default: generator.DefaultName(n), MaxLength: &maxName},
			{Key: generator.DevicesKey(n), Type: abi.TypeListEnum, Label: "Devices",
				Description: "Files are kept playable on every device you pick. Leave empty to not use this group.", Options: devices, Default: def},
			{Key: generator.SizesKey(n), Type: abi.TypeListEnum, Label: "Sizes",
				Description: "Each size becomes one profile for series and movies.", Options: sizes, MinItems: 1, Default: []any{"medium"}},
			{Key: generator.ReceiverKey(n), Type: abi.TypeBool, Label: "Do you play sound through a soundbar or AV receiver?", Default: false},
		}
		m.Settings.Fields = append(m.Settings.Fields, fields...)
		group := abi.Group{Title: fmt.Sprintf("Device group %d", n), Fields: []string{fields[0].Key, fields[1].Key, fields[2].Key, fields[3].Key}}
		if n > 1 {
			group.Description = "Optional: another set of devices that gets its own profiles."
		}
		m.Settings.Groups = append(m.Settings.Groups, group)
	}
	return m
}

// deviceOptions lists devices by family order, then data order; the
// exclusive baseline comes first and retired devices are labelled.
func deviceOptions(cat catalogue.Catalogue) []abi.Option {
	order := map[string]int{}
	labels := map[string]string{}
	for _, f := range cat.Families {
		order[f.ID], labels[f.ID] = f.Order, f.Label
	}
	devs := append([]catalogue.Device(nil), cat.Devices...)
	sort.SliceStable(devs, func(i, j int) bool {
		if devs[i].Exclusive != devs[j].Exclusive {
			return devs[i].Exclusive
		}
		return order[devs[i].Family] < order[devs[j].Family]
	})
	out := make([]abi.Option, 0, len(devs))
	for _, d := range devs {
		o := abi.Option{Value: d.ID, Label: d.Label, Group: labels[d.Family], Exclusive: d.Exclusive}
		if d.Status == catalogue.Retired {
			o.Label += " (retired)"
		}
		out = append(out, o)
	}
	return out
}

// FromData decodes the devices and tiers files and renders the manifest.
func FromData(devices, tiers []byte) ([]byte, error) {
	cat, err := catalogue.Decode(devices)
	if err != nil {
		return nil, err
	}
	t, err := catalogue.DecodeTiers(tiers)
	if err != nil {
		return nil, err
	}
	return JSON(Build(cat, t))
}

// JSON renders the manifest as manifest.json.
func JSON(m abi.Manifest) ([]byte, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	return append(b, '\n'), err
}
