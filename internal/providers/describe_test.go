// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestCheckDescribe(t *testing.T) {
	s := abi.Schema{Fields: []abi.Field{{Key: "a", Type: abi.TypeBool, Label: "A"}}}
	good := abi.Describe{DataVersion: "1", Onboarding: &abi.Onboarding{Title: "Set up", Steps: []abi.OnboardingStep{{Title: "One", Fields: []string{"a"}}}}}
	if errs := CheckDescribe(good, s); len(errs) > 0 {
		t.Fatal(errs)
	}
	if errs := CheckDescribe(abi.Describe{}, s); len(errs) > 0 {
		t.Fatal("no onboarding is fine", errs)
	}
	bad := abi.Describe{DataVersion: "‮", Onboarding: &abi.Onboarding{Title: "", Steps: []abi.OnboardingStep{
		{Title: "x", Fields: []string{"a", "a", "a", "a", "ghost"}}, {Title: "y"}, {Title: "y"}, {Title: "y"}, {Title: "y"}, {Title: "y"}}}}
	var got []string
	for _, e := range CheckDescribe(bad, s) {
		got = append(got, e.Path)
	}
	for _, want := range []string{"dataVersion", "onboarding.title", "onboarding.steps", "onboarding.steps.0.fields", "onboarding.steps.0.fields.4", "onboarding.steps.1.fields"} {
		if !strings.Contains(" "+strings.Join(got, " ")+" ", " "+want+" ") {
			t.Errorf("missing %s in %v", want, got)
		}
	}
}
