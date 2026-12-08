// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugintest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
	"github.com/jrand0m/lootarr/sdk/go/plugintest"
)

type fakeProvider struct{ fail bool }

func (f fakeProvider) Describe() (abi.Describe, error) {
	return abi.Describe{DataVersion: "1", Onboarding: &abi.Onboarding{Title: "Set up", Steps: []abi.OnboardingStep{{Title: "S", Fields: []string{"a"}}}}}, nil
}

func (f fakeProvider) Generate(r abi.GenerateRequest) (abi.Declaration, error) {
	if f.fail {
		return abi.Declaration{}, errors.New("broken")
	}
	name, _ := r.Settings["name"].(string)
	return abi.Declaration{Formats: []abi.FormatDecl{{Key: "f", Name: name, Conditions: []abi.ConditionDecl{{Kind: "codec", Values: r.Host.Conditions["codec"]}}}}}, nil
}

func TestProfileProviderHarness(t *testing.T) {
	h := plugintest.New(plugintest.Host{})
	plugin.ServeProfiles(fakeProvider{})
	caps, err := h.Capabilities()
	if err != nil || caps.Kind != abi.KindProfiles || !strings.Contains(strings.Join(caps.Ops, ","), abi.OpGenerate) {
		t.Fatalf("caps %+v %v", caps, err)
	}
	d, err := h.Describe()
	if err != nil || d.Onboarding.Steps[0].Fields[0] != "a" {
		t.Fatalf("describe %+v %v", d, err)
	}
	decl, raw, err := h.Generate(abi.GenerateRequest{Settings: map[string]any{"name": "N"},
		Host: abi.HostModel{Conditions: map[string][]string{"codec": {"h264"}}}})
	if err != nil || decl.Formats[0].Name != "N" || decl.Formats[0].Conditions[0].Values[0] != "h264" || !strings.Contains(string(raw), `"formats"`) {
		t.Fatalf("generate %+v %s %v", decl, raw, err)
	}
	plugin.ServeProfiles(fakeProvider{fail: true})
	if _, _, err := h.Generate(abi.GenerateRequest{}); err == nil || plugin.ClassOf(err) != abi.ClassServerError {
		t.Errorf("a provider error must reach the caller classified: %v", err)
	}
	plugin.SetKind(abi.KindDownloader)
}
