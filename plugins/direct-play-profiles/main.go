// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command direct-play-profiles is a profile-provider module: the owner picks
// the devices they watch on and the file sizes they want, and the module
// declares custom formats and quality profiles that only accept releases
// every chosen device plays directly. Build it with
//
//	just build plugins direct-play-profiles
//
// and check it with `lootarr plugin test <file.wasm>`. After editing
// data/devices.json or data/tiers.json run go generate here to refresh
// manifest.json.
package main

//go:generate go run ./gen/cmd/manifestgen

import (
	_ "embed"
	"encoding/json"
	"errors"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/generator"
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
)

//go:embed manifest.json
var manifestJSON []byte

// manifest is plugin.json, generated from the device data.
func manifest() plugin.Manifest {
	var m plugin.Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		panic("manifest.json: " + err.Error())
	}
	return m
}

type provider struct{}

// onboarding walks place 1 the way you watch: the screen, the box, the
// app, the sound, then sizes and upgrades.
var onboarding = abi.Onboarding{
	Title:       "Set up quality for the place you watch",
	Description: "Tell us what you watch on, from the screen to the speakers. You can change this later on the plugin's page.",
	Steps: []abi.OnboardingStep{
		{Title: "Where do you watch, and on which screen?", Description: "The screen decides the top resolution and whether HDR is worth keeping.",
			Fields: []string{generator.NameKey(1), generator.ScreenKey(1), generator.ScreenResKey(1), generator.ScreenHDRKey(1)}},
		{Title: "Which box plays the files?", Description: "Files will play on every box you pick.",
			Fields: []string{generator.DevicesKey(1)}},
		{Title: "Which app do you play with?", Description: "Plex and Jellyfin fix some files on your server; the box's own player does not.",
			Fields: []string{generator.AppKey(1)}},
		{Title: "What plays the sound?", Description: "It decides whether surround and Dolby Atmos are worth preferring.",
			Fields: []string{generator.SoundKey(1), generator.SoundChannelsKey(1), generator.SoundDecodeKey(1), generator.ReceiverKey(1)}},
		{Title: "How big, and when to upgrade?", Description: "Each size becomes a profile for series and movies; the limits keep every file under them.",
			Fields: []string{generator.SizesKey(1), generator.MovieGBKey(1), generator.EpisodeGBKey(1), generator.UpgradesKey(1)}},
	},
}

func (provider) Describe() (abi.Describe, error) {
	d, err := loaded()
	if err != nil {
		return abi.Describe{}, plugin.Errorf(abi.ClassServerError, "%v", err)
	}
	o := onboarding
	return abi.Describe{DataVersion: d.cat.Version, Onboarding: &o}, nil
}

func (provider) Generate(r abi.GenerateRequest) (abi.Declaration, error) {
	d, err := loaded()
	if err != nil {
		return abi.Declaration{}, plugin.Errorf(abi.ClassServerError, "%v", err)
	}
	groups, err := generator.Groups(r.Settings)
	if err == nil {
		var decl abi.Declaration
		decl, err = generator.Generate(d.cat, d.tiers.Tiers, groups, r.Host)
		if err == nil {
			return decl, nil
		}
	}
	var fe generator.FieldError
	if errors.As(err, &fe) {
		return abi.Declaration{}, plugin.Errorf(abi.ClassConfig, "%s", fe.Error())
	}
	return abi.Declaration{}, err
}

func init() { plugin.ServeProfiles(provider{}) }

func main() { plugin.Main(manifest()) }
