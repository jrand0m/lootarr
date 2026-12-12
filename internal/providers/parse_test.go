// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

const mod = "directplayprofiles"

func goodDecl() abi.Declaration {
	return abi.Declaration{
		Formats: []abi.FormatDecl{
			{Key: "g1playson", Name: "Plays on My devices", Conditions: []abi.ConditionDecl{
				{Kind: "codec", Values: []string{"h264", "h265"}}, {Kind: "audio", Values: []string{"aac", "ac3", "eac3"}}}},
			{Key: "g1nosound", Name: "Won't play on My devices: sound", Conditions: []abi.ConditionDecl{
				{Kind: "audio", Values: []string{"dts", "truehd"}}}},
			{Key: "g1hi10", Name: "Won't play on My devices: 10-bit H.264", Conditions: []abi.ConditionDecl{
				{Kind: "title", Pattern: `\bHi10P?\b`}, {Kind: "codec", Values: []string{"h264"}, Required: true}}},
		},
		Profiles: []abi.ProfileDecl{{Key: "g1medium", Name: "Medium · My devices", Kinds: []string{"tv", "movie"},
			Groups: []abi.GroupDecl{{Name: "720p WEB/Bluray", Qualities: []string{"webdl-720p", "webrip-720p", "bluray-720p"}},
				{Name: "1080p WEB/Bluray", Qualities: []string{"webdl-1080p", "webrip-1080p", "bluray-1080p"}}},
			Cutoff: "1080p WEB/Bluray", Upgrades: true, CutoffScore: 100, Step: 1,
			Scores: []abi.ScoreDecl{{Format: "g1playson", Score: 100}, {Format: "g1nosound", Reject: true}, {Format: "g1hi10", Reject: true}},
			Sizes:  []abi.SizeDecl{{Quality: "webdl-1080p", Min: 25, Preferred: 50, Max: 67}}}},
		Summary:  []string{"1 profile for series and movies: Medium"},
		Warnings: []abi.Warning{{Code: abi.WarnLimitingDevice, Text: "Apple TV limits this group."}, {Code: "brandNew", Text: "Something."}},
		Explain:  []abi.Section{{Title: "My devices: video", Lines: []string{"Plays: H.264, HEVC"}}},
	}
}

func raw(t *testing.T, d any) []byte {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParse(t *testing.T, d abi.Declaration) Validated {
	t.Helper()
	v, errs := Parse(raw(t, d), HostModel(), mod)
	if len(errs) > 0 {
		t.Fatalf("%v", errs)
	}
	return v
}

func TestParseGood(t *testing.T) {
	v := mustParse(t, goodDecl())
	fs, ps := v.Formats(), v.Profiles()
	if len(fs) != 3 || fs[0].Key != "directplayprofilxg1playson" || v.Local(fs[0].Key) != "g1playson" || v.Module() != mod {
		t.Fatalf("formats %+v", fs)
	}
	p := ps[0]
	if p.Key != "directplayprofilxg1medium" || p.Cutoff != "webdl-1080p" || p.MinUpgradeFormatScore != 1 || p.Formats[1].Format != "directplayprofilxg1nosound" || !p.Formats[1].Reject {
		t.Fatalf("profile %+v", p)
	}
	if w := v.Warnings(); w[1].Code != abi.WarnNotice {
		t.Errorf("unknown warning code must become notice: %+v", w)
	}
	if len(v.Summary()) != 1 || v.Explain()[0].Lines[0] != "Plays: H.264, HEVC" || len(v.Hash()) != 64 {
		t.Errorf("texts %+v %+v %s", v.Summary(), v.Explain(), v.Hash())
	}
	if again := mustParse(t, goodDecl()); again.Hash() != v.Hash() {
		t.Error("hash is not stable")
	}
	d := goodDecl()
	d.Summary = []string{"different text"}
	if mustParse(t, d).Hash() != v.Hash() {
		t.Error("texts must not change the documents' hash")
	}
	d.Profiles[0].Sizes[0].Max = 70
	if mustParse(t, d).Hash() == v.Hash() {
		t.Error("a document change must change the hash")
	}
}

func TestParseCutoffQualityID(t *testing.T) {
	d := goodDecl()
	d.Profiles[0].Cutoff = "bluray-1080p"
	if p := mustParse(t, d).Profiles()[0]; p.Cutoff != "bluray-1080p" {
		t.Fatalf("cutoff %s", p.Cutoff)
	}
}

func TestParseHostile(t *testing.T) {
	cases := map[string]struct {
		mutate func(*abi.Declaration)
		path   string
	}{
		"unknown kind":  {func(d *abi.Declaration) { d.Formats[0].Conditions[0].Kind = "subtitle" }, "formats.0.conditions.0.kind"},
		"regex as kind": {func(d *abi.Declaration) { d.Formats[0].Conditions[0].Kind = "regex" }, "formats.0.conditions.0.kind"},
		"unknown value": {func(d *abi.Declaration) { d.Formats[0].Conditions[0].Values = []string{"h266"} }, "formats.0.conditions.0.values.0"},
		"language not offered": {func(d *abi.Declaration) {
			d.Formats[0].Conditions[0] = abi.ConditionDecl{Kind: "language", Values: []string{"en"}}
		}, "formats.0.conditions.0.kind"},
		"range":                {func(d *abi.Declaration) { d.Formats[0].Conditions[0].Min = 1 }, "formats.0.conditions.0.min"},
		"pattern on values":    {func(d *abi.Declaration) { d.Formats[0].Conditions[0].Pattern = "x" }, "formats.0.conditions.0.pattern"},
		"values on title":      {func(d *abi.Declaration) { d.Formats[2].Conditions[0].Values = []string{"x"} }, "formats.2.conditions.0.pattern"},
		"bad regex":            {func(d *abi.Declaration) { d.Formats[2].Conditions[0].Pattern = "(" }, "formats.2.conditions.0.pattern"},
		"no conditions":        {func(d *abi.Declaration) { d.Formats[0].Conditions = nil }, "formats.0.conditions"},
		"bidi name":            {func(d *abi.Declaration) { d.Formats[0].Name = "evil‮txt" }, "formats.0.name"},
		"empty name":           {func(d *abi.Declaration) { d.Formats[0].Name = " " }, "formats.0.name"},
		"long name":            {func(d *abi.Declaration) { d.Profiles[0].Name = strings.Repeat("a", 81) }, "profiles.0.name"},
		"bad key":              {func(d *abi.Declaration) { d.Formats[0].Key = "G1" }, "formats.0.key"},
		"long key":             {func(d *abi.Declaration) { d.Formats[0].Key = strings.Repeat("a", 25) }, "formats.0.key"},
		"duplicate key":        {func(d *abi.Declaration) { d.Formats[1].Key = "g1playson" }, "formats.1.key"},
		"dangling score":       {func(d *abi.Declaration) { d.Profiles[0].Scores[0].Format = "ghost" }, "profiles.0.scores.0.format"},
		"unknown quality":      {func(d *abi.Declaration) { d.Profiles[0].Groups[0].Qualities[0] = "vhs-240p" }, "profiles.0.groups.0.qualities.0"},
		"unknown size quality": {func(d *abi.Declaration) { d.Profiles[0].Sizes[0].Quality = "vhs-240p" }, "profiles.0.sizes.0.quality"},
		"size not allowed":     {func(d *abi.Declaration) { d.Profiles[0].Sizes[0].Quality = "webdl-2160p" }, "profiles.0.sizes.0.quality"},
		"music kind":           {func(d *abi.Declaration) { d.Profiles[0].Kinds = []string{"music"} }, "profiles.0.kinds.0"},
		"no kinds":             {func(d *abi.Declaration) { d.Profiles[0].Kinds = nil }, "profiles.0.kinds"},
		"bad cutoff":           {func(d *abi.Declaration) { d.Profiles[0].Cutoff = "2160p" }, "profiles.0.cutoff"},
		"double score":         {func(d *abi.Declaration) { d.Profiles[0].Scores[1].Format = "g1playson" }, "profiles.0.scores.1.format"},
		"bad size":             {func(d *abi.Declaration) { d.Profiles[0].Sizes[0].Max = 1 }, "profiles.0.sizes.0.max"},
		"html summary is text": {func(d *abi.Declaration) { d.Summary = []string{"zero​width"} }, "summary.0"},
		"bidi warning":         {func(d *abi.Declaration) { d.Warnings[0].Text = "‮" }, "warnings.0.text"},
		"bidi explain":         {func(d *abi.Declaration) { d.Explain[0].Lines[0] = "‮" }, "explain.0.lines.0"},
		"10k formats":          {func(d *abi.Declaration) { d.Formats = make([]abi.FormatDecl, 10000) }, "formats"},
		"33 profiles":          {func(d *abi.Declaration) { d.Profiles = make([]abi.ProfileDecl, 33) }, "profiles"},
		"too many summary":     {func(d *abi.Declaration) { d.Summary = make([]string, 11) }, "summary"},
		"too many warnings":    {func(d *abi.Declaration) { d.Warnings = make([]abi.Warning, 21) }, "warnings"},
		"too many explain":     {func(d *abi.Declaration) { d.Explain = []abi.Section{{Title: "x", Lines: make([]string, 201)}} }, "explain"},
		"41 conditions":        {func(d *abi.Declaration) { d.Formats[0].Conditions = make([]abi.ConditionDecl, 41) }, "formats.0.conditions"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			d := goodDecl()
			c.mutate(&d)
			_, errs := Parse(raw(t, d), HostModel(), mod)
			if !hasPath(errs, c.path) {
				t.Fatalf("want an error at %s, got %v", c.path, errs)
			}
		})
	}
}

func hasPath(errs []PathError, path string) bool {
	for _, e := range errs {
		if e.Path == path {
			return true
		}
	}
	return false
}

func TestParseRefusesMalformedResults(t *testing.T) {
	big := []byte(fmt.Sprintf(`{"formats":[],"profiles":[],"summary":[%q]}`, strings.Repeat("a", 2<<20)))
	for name, b := range map[string][]byte{
		"2 MiB":         big,
		"not json":      []byte("<html>"),
		"unknown field": []byte(`{"formats":[],"profiles":[],"script":"x"}`),
		"wrong type":    []byte(`{"formats":{}}`),
	} {
		if _, errs := Parse(b, HostModel(), mod); !hasPath(errs, "result") {
			t.Errorf("%s: %v", name, errs)
		}
	}
}

func TestParseEmptyDeclaration(t *testing.T) {
	v, errs := Parse([]byte(`{"formats":[],"profiles":[]}`), HostModel(), mod)
	if len(errs) > 0 || len(v.Formats()) != 0 || v.Hash() == "" {
		t.Fatalf("%v %+v", errs, v)
	}
}

func TestParseCarriesCeilings(t *testing.T) {
	d := goodDecl()
	d.Profiles[0].Ceilings = &abi.CeilingsDecl{Movie: 10, Episode: 3}
	got := mustParse(t, d).Profiles()[0].Ceilings
	if got == nil || got.Movie != 10 || got.Episode != 3 {
		t.Fatalf("ceilings %+v", got)
	}
	d.Profiles[0].Ceilings = &abi.CeilingsDecl{Movie: 80}
	_, errs := Parse(raw(t, d), HostModel(), mod)
	if len(errs) != 1 || errs[0].Path != "profiles.0.ceilings.movie" {
		t.Fatalf("errors %v", errs)
	}
	if mustParse(t, goodDecl()).Profiles()[0].Ceilings != nil {
		t.Fatal("no ceilings declared: none stored")
	}
}
