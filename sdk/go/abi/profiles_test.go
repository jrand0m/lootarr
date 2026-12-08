// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package abi

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func roundTrip[T any](t *testing.T, in T) T {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip changed the value:\n in  %+v\n out %+v", in, out)
	}
	return out
}

func TestDeclarationRoundTrip(t *testing.T) {
	d := Declaration{
		Formats: []FormatDecl{{Key: "g1playson", Name: "Plays on My devices", Conditions: []ConditionDecl{
			{Kind: "codec", Values: []string{"h264", "h265"}},
			{Kind: "title", Pattern: `\bHi10P?\b`, Negate: true, Required: true},
			{Kind: "size", Min: 1, Max: 2}}}},
		Profiles: []ProfileDecl{{Key: "g1medium", Name: "Medium · My devices", Kinds: []string{"tv", "movie"},
			Groups: []GroupDecl{{Name: "1080p WEB/Bluray", Qualities: []string{"webdl-1080p"}}}, Cutoff: "1080p WEB/Bluray",
			Upgrades: true, Scores: []ScoreDecl{{Format: "g1playson", Score: 100}, {Format: "g1nosound", Reject: true}},
			CutoffScore: 100, Step: 1, Sizes: []SizeDecl{{Quality: "webdl-1080p", Min: 25, Preferred: 50, Max: 67}}}},
		Summary:  []string{"2 profiles"},
		Warnings: []Warning{{Code: WarnLimitingDevice, Text: "x"}},
		Explain:  []Section{{Title: "video", Lines: []string{"Plays: H.264"}}},
	}
	roundTrip(t, d)
	b, _ := json.Marshal(d.Profiles[0])
	for _, want := range []string{`"minScore":0`, `"cutoffScore":100`, `"cutoff":"1080p WEB/Bluray"`, `"step":1`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("profile JSON %s lacks %s", b, want)
		}
	}
}

func TestDescribeAndRequestRoundTrip(t *testing.T) {
	roundTrip(t, Describe{DataVersion: "2026.12.0", Onboarding: &Onboarding{Title: "Set up", Steps: []OnboardingStep{
		{Title: "Devices", Fields: []string{"g1Devices", "g1Receiver"}}}}})
	roundTrip(t, GenerateRequest{Settings: map[string]any{"g1Name": "My devices"}, Host: HostModel{Model: 1,
		Conditions: map[string][]string{"codec": {"h264"}, ConditionRegex: {"title"}},
		Qualities:  []HostQuality{{ID: "webdl-1080p", Resolution: 1080, Source: "webdl"}}, SizeUnit: "MB/min",
		Limits: HostLimits{Formats: 64, Profiles: 32, ConditionsPerFormat: 40, ExplainLines: 200}}})
	if b, _ := json.Marshal(Describe{}); string(b) != "{}" {
		t.Errorf("empty describe = %s; onboarding must be omitted", b)
	}
}

func TestListEnumOptionRoundTrip(t *testing.T) {
	f := Field{Key: "g1Devices", Type: TypeListEnum, Label: "Devices", MinItems: 1, MaxItems: 10,
		Options: []Option{{Value: "any", Label: "Any device", Exclusive: true}, {Value: "ps5", Label: "PlayStation 5", Group: "Consoles"}},
		Default: []any{"any"}}
	roundTrip(t, f)
	if b, _ := json.Marshal(Option{Value: "a", Label: "A"}); string(b) != `{"value":"a","label":"A"}` {
		t.Errorf("plain option = %s; group and exclusive must be omitted", b)
	}
}

func TestWarningCodesAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range WarningCodes {
		if seen[c] {
			t.Errorf("duplicate code %s", c)
		}
		seen[c] = true
	}
	if !seen[WarnNotice] || len(WarningCodes) != 8 {
		t.Errorf("codes = %v", WarningCodes)
	}
}
