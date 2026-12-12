// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

var update = flag.Bool("update", false, "rewrite the golden declarations")

func shipped(t *testing.T) catalogue.Catalogue {
	t.Helper()
	b, err := os.ReadFile("../data/devices.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalogue.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Golden settings: each becomes testdata/<name>.json.
var goldens = map[string]map[string]any{
	"one-group-one-tier": {"g1Devices": []any{"ps5"}, "g1Sizes": []any{"medium"}},
	"ps5-appletv4k1": {"g1Name": "My devices", "g1Devices": []any{"ps5", "appleTv4kGen1"}, "g1Sizes": []any{"medium", "high"},
		"g1Receiver": false},
	"living-room": livingRoom(),
	"owner-shape": {
		"g1Name": "PS5", "g1Devices": []any{"ps5"}, "g1Sizes": []any{"low", "medium", "high", "ultra"},
		"g2Name": "Apple TV 4K 1st", "g2Devices": []any{"appleTv4kGen1"}, "g2Sizes": []any{"low", "medium", "high", "ultra"},
		"g3Name": "Apple TV 4K 3rd", "g3Devices": []any{"appleTv4kGen3Wifi"}, "g3Sizes": []any{"low", "medium", "high", "ultra"},
		"g4Name": "Universal", "g4Devices": []any{"any"}, "g4Sizes": []any{"low", "medium", "high", "ultra"},
	},
}

func generate(t *testing.T, settings map[string]any) abi.Declaration {
	t.Helper()
	groups, err := Groups(settings)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Generate(shipped(t), tiers(t), groups, host(t))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGoldenDeclarations(t *testing.T) {
	for name, settings := range goldens {
		t.Run(name, func(t *testing.T) {
			got, _ := json.MarshalIndent(generate(t, settings), "", "  ")
			got = append(got, '\n')
			again, _ := json.MarshalIndent(generate(t, settings), "", "  ")
			if !bytes.Equal(got[:len(got)-1], again) {
				t.Fatal("not deterministic")
			}
			path := "../testdata/" + name + ".json"
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("%s differs: go test ./plugins/direct-play-profiles/generator -update, then review the diff", path)
			}
		})
	}
}

func TestOwnerShape(t *testing.T) {
	d := generate(t, goldens["owner-shape"])
	if len(d.Profiles) > 32 || len(d.Formats) > 64 {
		t.Fatalf("%d profiles, %d formats", len(d.Profiles), len(d.Formats))
	}
	names := map[string]bool{}
	for _, p := range d.Profiles {
		names[p.Name] = true
	}
	for _, want := range []string{"Low · PS5", "Medium · Apple TV 4K 1st", "Medium · Universal"} {
		if !names[want] {
			t.Errorf("missing %s in %v", want, names)
		}
	}
	if !strings.HasPrefix(d.Summary[0], "profiles") && !strings.Contains(d.Summary[0], "profiles for series and movies") {
		t.Errorf("summary %v", d.Summary)
	}
	lines := 0
	for _, s := range d.Explain {
		lines += len(s.Lines)
	}
	if lines > 200 || len(d.Warnings) > 20 || len(d.Summary) > 10 {
		t.Errorf("limits: %d lines, %d warnings, %d summary", lines, len(d.Warnings), len(d.Summary))
	}
}

// The summary stays in plain words; a limiting-device warning names the
// formats a device blocks, since that is what the owner acts on.
func TestSummaryAvoidsFormatNames(t *testing.T) {
	d := generate(t, goldens["ps5-appletv4k1"])
	for _, s := range d.Summary {
		for _, jargon := range []string{"HEVC", "H.264", "HDR10", "Dolby", "DTS", "AAC", "MKV"} {
			if strings.Contains(s, jargon) {
				t.Errorf("%q names %s outside the explanation", s, jargon)
			}
		}
	}
}

func TestGroupsFromSettings(t *testing.T) {
	gs, err := Groups(map[string]any{"g1Devices": []string{"ps5"}, "g1Sizes": []string{"low"}, "g2Devices": []any{}, "g3Devices": []any{"any"}, "g3Sizes": []any{"high"}, "g3Receiver": true})
	if err != nil || len(gs) != 2 || gs[0].Name != "My devices" || gs[1].Name != "Group 3" || !gs[1].Receiver {
		t.Fatalf("%+v %v", gs, err)
	}
	_, err = Groups(map[string]any{"g2Devices": []any{"ps5"}, "g2Sizes": []any{}})
	var fe FieldError
	if !asField(err, &fe) || fe.Field != "g2Sizes" {
		t.Fatalf("devices without sizes: %v", err)
	}
	if _, err := Generate(shipped(t), tiers(t), []Group{{Index: 1, Name: "X", Devices: []string{"toaster"}, Sizes: []string{"low"}}}, host(t)); !asField(err, &fe) || fe.Field != "g1Devices" {
		t.Fatalf("unknown device: %v", err)
	}
	if d, _ := Generate(shipped(t), tiers(t), nil, host(t)); len(d.Profiles) != 0 || len(d.Explain) != 2 {
		t.Fatalf("no groups %+v", d)
	}
}

func asField(err error, fe *FieldError) bool {
	if e, ok := err.(FieldError); ok {
		*fe = e
		return true
	}
	return false
}

func TestRetiredAndEmptyGroups(t *testing.T) {
	cat := shipped(t)
	for i := range cat.Devices {
		if cat.Devices[i].ID == "ps4" {
			cat.Devices[i].Status = catalogue.Retired
		}
	}
	d, err := Generate(cat, tiers(t), []Group{{Index: 1, Name: "Old", Devices: []string{"ps4"}, Sizes: []string{"low"}},
		{Index: 2, Name: "Browser", Devices: []string{"chrome"}, Sizes: []string{"low"}}}, host(t))
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]bool{}
	for _, w := range d.Warnings {
		codes[w.Code] = true
	}
	if !codes[abi.WarnRetiredDevice] {
		t.Errorf("retired warning missing: %v", d.Warnings)
	}
	for _, p := range d.Profiles {
		if strings.HasPrefix(p.Key, "g2") && codes[abi.WarnEmptyIntersection] {
			t.Errorf("an empty group made profile %s", p.Key)
		}
	}
}

func BenchmarkGenerateOwnerShape(b *testing.B) {
	t := &testing.T{}
	cat, tt, h := shipped(t), tiers(t), host(t)
	groups, _ := Groups(goldens["owner-shape"])
	for b.Loop() {
		if _, err := Generate(cat, tt, groups, h); err != nil {
			b.Fatal(err)
		}
	}
}
