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
	if len(m.Settings.Fields) != 16 || m.Settings.Fields[2].Options[0].Label != "Low: Small." || m.Settings.Groups[1].Description == "" || m.Settings.Groups[0].Description != "" {
		t.Fatalf("%+v", m.Settings.Groups)
	}
	if d, _ := m.Settings.Fields[1].Default.([]any); len(d) != 1 || d[0] != "any" {
		t.Errorf("group 1 defaults to any: %v", m.Settings.Fields[1].Default)
	}
	if d, _ := m.Settings.Fields[5].Default.([]any); len(d) != 0 {
		t.Errorf("other groups start empty: %v", m.Settings.Fields[5].Default)
	}
}

func TestBuildFieldRules(t *testing.T) {
	m := Build(catalogue.Catalogue{}, catalogue.Tiers{})
	for n := 1; n <= 4; n++ {
		g := m.Settings.Groups[n-1]
		want := []string{fmt.Sprintf("g%dName", n), fmt.Sprintf("g%dDevices", n), fmt.Sprintf("g%dSizes", n), fmt.Sprintf("g%dReceiver", n)}
		if !slices.Equal(g.Fields, want) || g.Title != fmt.Sprintf("Device group %d", n) {
			t.Fatalf("group %d: %+v", n, g)
		}
	}
	if f := m.Settings.Fields[2]; f.MinItems != 1 {
		t.Fatalf("sizes need one choice: %+v", f)
	}
	if f := m.Settings.Fields[3]; f.Default != false {
		t.Fatalf("receiver defaults to no: %v", f.Default)
	}
	same := catalogue.Catalogue{Families: []catalogue.Family{{ID: "a", Label: "A"}},
		Devices: []catalogue.Device{{ID: "first", Family: "a"}, {ID: "second", Family: "a"}, {ID: "third", Family: "a"}}}
	if o := deviceOptions(same); o[0].Value != "first" || o[1].Value != "second" || o[2].Value != "third" {
		t.Fatalf("data order within a family: %+v", o)
	}
}
