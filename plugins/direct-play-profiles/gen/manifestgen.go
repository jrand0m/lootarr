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
	Version = "1.2.0"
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
	for n := 1; n <= generator.MaxGroups; n++ {
		fields := placeFields(cat, n, devices, sizes)
		group := abi.Group{Title: fmt.Sprintf("Place %d", n)}
		for _, f := range fields {
			group.Fields = append(group.Fields, f.Key)
		}
		if n > 1 {
			group.Description = "Optional: another place, with its own screen, box and sound, that gets its own profiles."
		}
		m.Settings.Fields = append(m.Settings.Fields, fields...)
		m.Settings.Groups = append(m.Settings.Groups, group)
	}
	return m
}

func f64(v float64) *float64 { return &v }

func when(key, value string) *abi.Condition { return &abi.Condition{Field: key, Equals: value} }

// placeFields are place n's fields in the order the wizard asks them:
// screen, box, player app, sound system, then sizes and upgrades.
func placeFields(cat catalogue.Catalogue, n int, devices, sizes []abi.Option) []abi.Field {
	maxName, one := 40, 1
	def := []any{}
	if n == 1 {
		def = []any{"any"}
	}
	gb := func(key, label, desc string, max float64) abi.Field {
		return abi.Field{Key: key, Type: abi.TypeNumber, Label: label, Description: desc, Min: f64(0), Max: f64(max), Step: f64(0.5), Decimals: &one, Default: 0.0}
	}
	return []abi.Field{
		{Key: generator.NameKey(n), Type: abi.TypeString, Label: "Name", Description: "Shown in the names of the profiles and rules this place makes.",
			Default: generator.DefaultName(n), MaxLength: &maxName},
		{Key: generator.ScreenKey(n), Type: abi.TypeEnum, Label: "Screen", Description: "The TV or projector you watch on. It decides the top resolution and whether HDR is worth keeping.",
			Options: partOptions(cat, catalogue.RoleScreen, "your screen"), Default: generator.Unset},
		{Key: generator.ScreenResKey(n), Type: abi.TypeEnum, Label: "Screen resolution", VisibleWhen: when(generator.ScreenKey(n), generator.Manual),
			Options: []abi.Option{{Value: "p720", Label: "720p"}, {Value: "p1080", Label: "1080p (Full HD)"}, {Value: "p1440", Label: "1440p"}, {Value: "p2160", Label: "4K"}}, Default: "p1080"},
		{Key: generator.ScreenHDRKey(n), Type: abi.TypeListEnum, Label: "HDR the screen shows", Description: "Leave empty for a screen without HDR.",
			VisibleWhen: when(generator.ScreenKey(n), generator.Manual), Default: []any{},
			Options: []abi.Option{{Value: "hdr10", Label: "HDR10"}, {Value: "hdr10plus", Label: "HDR10+"}, {Value: "dv", Label: "Dolby Vision"}, {Value: "hlg", Label: "HLG"}}},
		{Key: generator.DevicesKey(n), Type: abi.TypeListEnum, Label: "Box or player",
			Description: "The device that plays the files: a streaming box, console or the TV itself. Pick more than one to keep files playable on all of them. Leave empty to not use this place.",
			Options:     devices, Default: def},
		{Key: generator.AppKey(n), Type: abi.TypeEnum, Label: "Player app", Description: "The app you play with. Plex and Jellyfin repackage files and convert sound on your server when the box cannot.",
			Options: partOptions(cat, catalogue.RoleApp, ""), Default: generator.Unset},
		{Key: generator.SoundKey(n), Type: abi.TypeEnum, Label: "Sound", Description: "What plays the sound. It decides whether surround and Dolby Atmos are worth preferring.",
			Options: partOptions(cat, catalogue.RoleSound, "your sound system"), Default: generator.Unset},
		{Key: generator.SoundChannelsKey(n), Type: abi.TypeEnum, Label: "Channels", VisibleWhen: when(generator.SoundKey(n), generator.Manual), Default: "stereo",
			Options: []abi.Option{{Value: "stereo", Label: "Stereo"}, {Value: "surround51", Label: "5.1 surround"}, {Value: "surround71", Label: "7.1 surround"}}},
		{Key: generator.SoundDecodeKey(n), Type: abi.TypeListEnum, Label: "Formats it plays", Description: "Leave empty when the box sends it plain sound.",
			VisibleWhen: when(generator.SoundKey(n), generator.Manual), Default: []any{},
			Options: []abi.Option{{Value: "ac3", Label: "Dolby Digital"}, {Value: "eac3", Label: "Dolby Digital Plus"}, {Value: "atmos", Label: "Dolby Atmos"},
				{Value: "truehd", Label: "Dolby TrueHD"}, {Value: "dts", Label: "DTS"}, {Value: "dtsHd", Label: "DTS-HD"}}},
		{Key: generator.ReceiverKey(n), Type: abi.TypeBool, Label: "Do you play sound through a soundbar or AV receiver?", Default: false,
			VisibleWhen: when(generator.SoundKey(n), generator.Unset)},
		{Key: generator.SizesKey(n), Type: abi.TypeListEnum, Label: "Sizes",
			Description: "Each size becomes one profile for series and movies.", Options: sizes, MinItems: 1, Default: []any{"medium"}},
		gb(generator.MovieGBKey(n), "Most GB per movie", "0 means no limit. Files over it are not grabbed; files you have over it stay until you choose to replace them.", 50),
		gb(generator.EpisodeGBKey(n), "Most GB per episode", "0 means no limit. A season pack counts per episode.", 15),
		{Key: generator.UpgradesKey(n), Type: abi.TypeEnum, Label: "Upgrades", Default: generator.UpgradeGoodEnough,
			Options: []abi.Option{{Value: generator.UpgradeGoodEnough, Label: "Until good enough: stop at a file that plays directly at the top quality"},
				{Value: generator.UpgradeKeepImproving, Label: "Keep improving: also chase the preferred sound, within your limits"},
				{Value: generator.UpgradeNever, Label: "Never: keep the first file that fits"}}},
		{Key: generator.OverridesKey(n), Type: abi.TypeListString, Label: "Your own answers",
			Description: "One per line, e.g. container/mkv=unsupported or audio/dts=penalty. They win over the device data."},
	}
}

// partOptions lists a role's parts: "Not set" first, then the data, then
// "Enter it yourself" when the role takes a manual entry.
func partOptions(cat catalogue.Catalogue, role, manual string) []abi.Option {
	out := []abi.Option{{Value: generator.Unset, Label: "Not set"}}
	for _, p := range cat.Parts(role) {
		o := abi.Option{Value: p.ID, Label: p.Label}
		if p.Status == catalogue.Retired {
			o.Label += " (retired)"
		}
		out = append(out, o)
	}
	if manual != "" {
		out = append(out, abi.Option{Value: generator.Manual, Label: "Enter " + manual + " yourself"})
	}
	return out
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
