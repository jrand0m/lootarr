// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package catalogue

import (
	"encoding/json"
	"strings"
	"testing"
)

func ptr(s string) *string { return &s }

// fixture builds a valid catalogue: every required family, one source, a
// device with every row known, one inheriting it and the any baseline.
func fixture() Catalogue {
	c := Catalogue{Schema: 1, Version: "test.1", Sources: []Source{{ID: "s1", Title: "Spec page", URL: "https://example.org/spec", Checked: "2026-11-28"}}}
	for i, f := range append([]string{"any"}, RequiredFamilies...) {
		c.Families = append(c.Families, Family{ID: f, Label: strings.ToUpper(f[:1]) + f[1:], Order: i * 10})
	}
	rows := map[string]Row{}
	for _, k := range Keys() {
		switch k {
		case DimResolution:
			rows[k] = Row{Value: 2160, Source: "s1"}
		case DimFramerate:
			rows[k] = Row{Value: 60, Source: "s1"}
		default:
			rows[k] = Row{State: Supported, Source: "s1"}
		}
	}
	unknown := map[string]Row{}
	for k := range rows {
		unknown[k] = Row{State: Unknown}
	}
	c.Devices = []Device{
		{ID: "box", Family: "otherBoxes", Label: "Box", Year: 2020, Status: Active, Rows: rows},
		{ID: "boxPro", Family: "otherBoxes", Label: "Box Pro", Year: 2021, Status: Active, Inherits: ptr("box"),
			Rows: map[string]Row{"audio/truehd": {State: Passthrough, Source: "s1"}}},
		{ID: "any", Family: "any", Label: "Any device", Status: Active, Exclusive: true, Rows: unknown},
	}
	return c
}

func TestFixtureIsValid(t *testing.T) {
	if errs := Check(fixture()); len(errs) > 0 {
		t.Fatal(errs)
	}
	idx := fixture().Index()
	if idx["boxPro"].Rows["audio/truehd"].State != Passthrough || idx["boxPro"].Rows["video/h264"].State != Supported || idx["boxPro"].Inherits != nil {
		t.Fatalf("inherits not resolved: %+v", idx["boxPro"].Rows["video/h264"])
	}
	if len(Keys()) != 2+5+9+5+13+4 {
		t.Fatalf("keys %d", len(Keys()))
	}
	if s, ok := fixture().Source("s1"); !ok || s.Checked != "2026-11-28" {
		t.Error("source lookup")
	}
	if _, ok := fixture().Source("nope"); ok {
		t.Error("unknown source found")
	}
}

func TestDecodeIsStrict(t *testing.T) {
	b, _ := json.Marshal(fixture())
	if _, err := Decode(b); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(b), `"schema":1`, `"schema":1,"extra":true`, 1)
	if _, err := Decode([]byte(bad)); err == nil {
		t.Fatal("unknown field accepted")
	}
	row := strings.Replace(string(b), `"source":"s1"`, `"source":"s1","checkd":"x"`, 1)
	if _, err := Decode([]byte(row)); err == nil {
		t.Fatal("unknown row field accepted")
	}
}

func TestCheckRules(t *testing.T) {
	cases := map[string]struct {
		mutate func(*Catalogue)
		want   string
	}{
		"missing row":          {func(c *Catalogue) { delete(c.Devices[0].Rows, "audio/dts") }, "row audio/dts is missing"},
		"missing via inherits": {func(c *Catalogue) { delete(c.Devices[0].Rows, "hdr/hlg") }, "boxPro: row hdr/hlg is missing"},
		"no source":            {func(c *Catalogue) { c.Devices[0].Rows["audio/dts"] = Row{State: Supported} }, "needs a declared source"},
		"unknown source":       {func(c *Catalogue) { c.Devices[0].Rows["audio/dts"] = Row{State: Supported, Source: "x"} }, "needs a declared source"},
		"no date":              {func(c *Catalogue) { c.Sources[0].Checked = "" }, "checked must be a date"},
		"bad date":             {func(c *Catalogue) { c.Sources[0].Checked = "2026-13-40" }, "checked must be a date"},
		"http url":             {func(c *Catalogue) { c.Sources[0].URL = "http://example.org" }, "https://"},
		"reused id":            {func(c *Catalogue) { c.Devices[1].ID = "box"; c.Devices[1].Inherits = nil }, "id is used twice"},
		"bad id":               {func(c *Catalogue) { c.Devices[0].ID = "Box-1" }, "id must be"},
		"unknown family":       {func(c *Catalogue) { c.Devices[0].Family = "toasters" }, "family \"toasters\" is not declared"},
		"required family":      {func(c *Catalogue) { c.Families = c.Families[:3] }, "families: roku is required"},
		"bad state":            {func(c *Catalogue) { c.Devices[0].Rows["video/h264"] = Row{State: Passthrough, Source: "s1"} }, "state \"passthrough\""},
		"fallback for audio":   {func(c *Catalogue) { c.Devices[0].Rows["audio/aac"] = Row{State: Fallback, Source: "s1"} }, "state \"fallback\""},
		"channels on video":    {func(c *Catalogue) { c.Devices[0].Rows["video/h264"] = Row{State: Supported, Channels: 2, Source: "s1"} }, "channels apply to audio"},
		"resolution range":     {func(c *Catalogue) { c.Devices[0].Rows[DimResolution] = Row{Value: 100, Source: "s1"} }, "between 480 and 4320"},
		"framerate range":      {func(c *Catalogue) { c.Devices[0].Rows[DimFramerate] = Row{Value: 999, Source: "s1"} }, "between 1 and 240"},
		"state on a limit":     {func(c *Catalogue) { c.Devices[0].Rows[DimResolution] = Row{State: Supported, Source: "s1"} }, "takes a value"},
		"extra row":            {func(c *Catalogue) { c.Devices[0].Rows["video/h266"] = Row{State: Unknown} }, "not in the vocabulary"},
		"chain": {func(c *Catalogue) {
			c.Devices = append(c.Devices, Device{ID: "boxMax", Family: "otherBoxes", Label: "Max", Status: Active, Inherits: ptr("boxPro")})
		}, "chains are limited"},
		"dangling inherits": {func(c *Catalogue) { c.Devices[1].Inherits = ptr("ghost") }, "inherits \"ghost\""},
		"two exclusive":     {func(c *Catalogue) { c.Devices[0].Exclusive = true }, "at most one"},
		"bidi label":        {func(c *Catalogue) { c.Devices[0].Label = "Box‮" }, "invisible or control"},
		"long label":        {func(c *Catalogue) { c.Devices[0].Label = strings.Repeat("x", 81) }, "longer than 80"},
		"bad status":        {func(c *Catalogue) { c.Devices[0].Status = "gone" }, "status must be"},
		"schema":            {func(c *Catalogue) { c.Schema = 2 }, "schema: is 2"},
		"no version":        {func(c *Catalogue) { c.Version = "" }, "version: is required"},
	}
	for name, cs := range cases {
		t.Run(name, func(t *testing.T) {
			c := fixture()
			cs.mutate(&c)
			var all []string
			for _, e := range Check(c) {
				all = append(all, e.Error())
			}
			if !strings.Contains(strings.Join(all, "\n"), cs.want) {
				t.Fatalf("want %q in:\n%s", cs.want, strings.Join(all, "\n"))
			}
		})
	}
}

func TestTiers(t *testing.T) {
	good := Tiers{Schema: 1, Tiers: []Tier{{ID: "medium", Label: "Medium", Text: "Good on most TVs.", Resolutions: []int{720, 1080},
		Sizes: map[string][3]float64{"720": {13, 25, 33}, "1080": {25, 50, 67}}}}}
	if errs := CheckTiers(good); len(errs) > 0 {
		t.Fatal(errs)
	}
	if s, ok := good.Tiers[0].Size(1080); !ok || s[2] != 67 {
		t.Fatal("size lookup")
	}
	b, _ := json.Marshal(good)
	if _, err := DecodeTiers(b); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeTiers([]byte(`{"schema":1,"tiers":[],"x":1}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
	for name, mutate := range map[string]func(*Tier){
		"min above preferred": func(t *Tier) { t.Sizes["720"] = [3]float64{30, 25, 33} },
		"missing size":        func(t *Tier) { delete(t.Sizes, "720") },
		"unsorted":            func(t *Tier) { t.Resolutions = []int{1080, 720} },
		"extra size":          func(t *Tier) { t.Sizes["2160"] = [3]float64{1, 2, 3} },
		"bad id":              func(t *Tier) { t.ID = "Medium!" },
	} {
		bad := Tiers{Schema: 1, Tiers: []Tier{{ID: "medium", Label: "Medium", Text: "x", Resolutions: []int{720, 1080},
			Sizes: map[string][3]float64{"720": {13, 25, 33}, "1080": {25, 50, 67}}}}}
		mutate(&bad.Tiers[0])
		if len(CheckTiers(bad)) == 0 {
			t.Errorf("%s accepted", name)
		}
	}
	if len(CheckTiers(Tiers{Schema: 2})) == 0 {
		t.Error("schema 2 accepted")
	}
}
