// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package gen

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestBuildFromTheShippedData(t *testing.T) {
	devices, _ := os.ReadFile("../data/devices.json")
	tiers, _ := os.ReadFile("../data/tiers.json")
	b, err := FromData(devices, tiers)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m["id"] != ID || m["kind"] != "profiles" {
		t.Fatalf("%s", b[:200])
	}
	if _, err := FromData([]byte("nope"), tiers); err == nil {
		t.Error("bad devices accepted")
	}
	if _, err := FromData(devices, []byte("nope")); err == nil {
		t.Error("bad tiers accepted")
	}
}

func TestDeviceOptionsOrderAndLabels(t *testing.T) {
	cat := catalogue.Catalogue{
		Families: []catalogue.Family{{ID: "b", Label: "B", Order: 20}, {ID: "a", Label: "A", Order: 10}, {ID: "any", Label: "Any", Order: 0}},
		Devices: []catalogue.Device{{ID: "x", Family: "b", Label: "X"}, {ID: "y", Family: "a", Label: "Y", Status: catalogue.Retired},
			{ID: "any", Family: "any", Label: "Any device", Exclusive: true}},
	}
	opts := deviceOptions(cat)
	if opts[0].Value != "any" || !opts[0].Exclusive || opts[1].Value != "y" || opts[1].Label != "Y (retired)" || opts[1].Group != "A" || opts[2].Value != "x" {
		t.Fatalf("%+v", opts)
	}
	m := Build(cat, catalogue.Tiers{Tiers: []catalogue.Tier{{ID: "low", Label: "Low", Text: "Small."}}})
	if len(m.Settings.Fields) != 60 || field(m, "g1Sizes").Options[0].Label != "Low: Small." || m.Settings.Groups[1].Description == "" || m.Settings.Groups[0].Description != "" {
		t.Fatalf("%+v", m.Settings.Groups)
	}
	if d, _ := field(m, "g1Devices").Default.([]any); len(d) != 1 || d[0] != "any" {
		t.Errorf("group 1 defaults to any: %v", field(m, "g1Devices").Default)
	}
	if d, _ := field(m, "g2Devices").Default.([]any); len(d) != 0 {
		t.Errorf("other groups start empty: %v", field(m, "g2Devices").Default)
	}
}

func TestBuildFieldRules(t *testing.T) {
	m := Build(catalogue.Catalogue{}, catalogue.Tiers{})
	for n := 1; n <= 4; n++ {
		g := m.Settings.Groups[n-1]
		var want []string
		for _, k := range []string{"Name", "Screen", "ScreenRes", "ScreenHdr", "Devices", "App", "Sound", "SoundChannels", "SoundDecode",
			"Receiver", "Sizes", "MovieGB", "EpisodeGB", "Upgrades", "Overrides"} {
			want = append(want, fmt.Sprintf("g%d%s", n, k))
		}
		if !slices.Equal(g.Fields, want) || g.Title != fmt.Sprintf("Place %d", n) {
			t.Fatalf("group %d: %+v", n, g)
		}
	}
	if f := field(m, "g1Sizes"); f.MinItems != 1 {
		t.Fatalf("sizes need one choice: %+v", f)
	}
	if f := field(m, "g1Receiver"); f.Default != false || f.VisibleWhen.Field != "g1Sound" || f.VisibleWhen.Equals != "unset" {
		t.Fatalf("receiver defaults to no: %v", f.Default)
	}
	same := catalogue.Catalogue{Families: []catalogue.Family{{ID: "a", Label: "A"}},
		Devices: []catalogue.Device{{ID: "first", Family: "a"}, {ID: "second", Family: "a"}, {ID: "third", Family: "a"}}}
	if o := deviceOptions(same); o[0].Value != "first" || o[1].Value != "second" || o[2].Value != "third" {
		t.Fatalf("data order within a family: %+v", o)
	}
}

func field(m abi.Manifest, key string) abi.Field {
	for _, f := range m.Settings.Fields {
		if f.Key == key {
			return f
		}
	}
	return abi.Field{}
}

func TestPlaceFields(t *testing.T) {
	cat := catalogue.Catalogue{Screens: []catalogue.Part{{ID: "tv1080", Label: "1080p TV"}, {ID: "old", Label: "Old TV", Status: catalogue.Retired}},
		Apps: []catalogue.Part{{ID: "plex", Label: "Plex"}}, Sounds: []catalogue.Part{{ID: "pair", Label: "Pair"}}}
	m := Build(cat, catalogue.Tiers{})
	values := func(key string) []string {
		var out []string
		for _, o := range field(m, key).Options {
			out = append(out, o.Value+"="+o.Label)
		}
		return out
	}
	if got := values("g2Screen"); !slices.Equal(got, []string{"unset=Not set", "tv1080=1080p TV", "old=Old TV (retired)", "manual=Enter your screen yourself"}) {
		t.Fatalf("screens %v", got)
	}
	if got := values("g1App"); !slices.Equal(got, []string{"unset=Not set", "plex=Plex"}) {
		t.Fatalf("apps %v", got)
	}
	if got := values("g1Sound"); got[len(got)-1] != "manual=Enter your sound system yourself" {
		t.Fatalf("sounds %v", got)
	}
	for key, cond := range map[string]string{"g3ScreenRes": "g3Screen=manual", "g3ScreenHdr": "g3Screen=manual",
		"g3SoundChannels": "g3Sound=manual", "g3SoundDecode": "g3Sound=manual"} {
		if c := field(m, key).VisibleWhen; c == nil || c.Field+"="+c.Equals != cond {
			t.Errorf("%s %+v", key, c)
		}
	}
	for key, max := range map[string]float64{"g1MovieGB": 50, "g1EpisodeGB": 15} {
		if f := field(m, key); f.Type != abi.TypeNumber || *f.Min != 0 || *f.Max != max || f.Default != 0.0 || *f.Decimals != 1 || *f.Step != 0.5 {
			t.Errorf("%s %+v", key, f)
		}
	}
	if f := field(m, "g1Upgrades"); f.Default != "goodEnough" || len(f.Options) != 3 {
		t.Errorf("upgrades %+v", f)
	}
	for _, key := range []string{"g1Screen", "g1App", "g1Sound"} {
		if field(m, key).Default != "unset" {
			t.Errorf("%s: existing setups keep working unchanged", key)
		}
	}
}
