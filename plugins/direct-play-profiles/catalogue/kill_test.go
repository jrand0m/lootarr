// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package catalogue

import (
	"strings"
	"testing"
)

func TestBoundaries(t *testing.T) {
	if !(Row{Value: 1}).Known() || (Row{}).Known() || (Row{State: Unknown}).Known() {
		t.Fatal("Known")
	}
	ok := fixture()
	ok.Devices[0].Label = strings.Repeat("x", 80)
	ok.Devices[0].Rows[DimResolution] = Row{Value: 4320, Source: "s1"}
	ok.Devices[0].Rows[DimFramerate] = Row{Value: 240, Source: "s1"}
	if errs := Check(ok); len(errs) != 0 {
		t.Fatal(errs)
	}
	ok.Devices[0].Rows[DimResolution] = Row{Value: 480, Source: "s1"}
	ok.Devices[0].Rows[DimFramerate] = Row{Value: 1, Source: "s1"}
	if errs := Check(ok); len(errs) != 0 {
		t.Fatal(errs)
	}
	for name, mutate := range map[string]func(*Catalogue){
		"res 479":       func(c *Catalogue) { c.Devices[0].Rows[DimResolution] = Row{Value: 479, Source: "s1"} },
		"res 4321":      func(c *Catalogue) { c.Devices[0].Rows[DimResolution] = Row{Value: 4321, Source: "s1"} },
		"fps 241":       func(c *Catalogue) { c.Devices[0].Rows[DimFramerate] = Row{Value: 241, Source: "s1"} },
		"dup family":    func(c *Catalogue) { c.Families = append(c.Families, c.Families[1]) },
		"dup source":    func(c *Catalogue) { c.Sources = append(c.Sources, c.Sources[0]) },
		"bad family":    func(c *Catalogue) { c.Families[1].ID = "Bad-id" },
		"bad source id": func(c *Catalogue) { c.Sources[0].ID = "Bad-id" },
	} {
		c := fixture()
		mutate(&c)
		if len(Check(c)) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestTierBoundaries(t *testing.T) {
	tier := func(res []int, sizes map[string][3]float64) Tiers {
		return Tiers{Schema: 1, Tiers: []Tier{{ID: "t", Label: "T", Text: "x", Resolutions: res, Sizes: sizes}}}
	}
	if errs := CheckTiers(tier([]int{720}, map[string][3]float64{"720": {0, 1, 1}})); len(errs) != 0 {
		t.Fatalf("one resolution, min 0, preferred = max: %v", errs)
	}
	for name, s := range map[string][3]float64{"negative": {-1, 1, 2}, "min = preferred": {1, 1, 2}, "preferred > max": {1, 2, 1.5}, "all equal": {1, 1, 1}} {
		if len(CheckTiers(tier([]int{720}, map[string][3]float64{"720": s}))) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
	if len(CheckTiers(tier(nil, nil))) == 0 {
		t.Error("no resolutions accepted")
	}
	dup := tier([]int{720}, map[string][3]float64{"720": {0, 1, 1}})
	dup.Tiers = append(dup.Tiers, dup.Tiers[0])
	if len(CheckTiers(dup)) == 0 {
		t.Error("repeated tier id accepted")
	}
}
