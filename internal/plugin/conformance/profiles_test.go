// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package conformance

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

type memProvider struct {
	flaky   bool
	calls   int
	badStep bool
	badDecl bool
}

func (m *memProvider) Describe(context.Context) (abi.Describe, error) {
	f := "name"
	if m.badStep {
		f = "ghost"
	}
	return abi.Describe{Onboarding: &abi.Onboarding{Title: "Set up", Steps: []abi.OnboardingStep{{Title: "Name", Fields: []string{f}}}}}, nil
}

func (m *memProvider) Generate(_ context.Context, r abi.GenerateRequest) (json.RawMessage, error) {
	m.calls++
	name, _ := r.Settings["name"].(string)
	if m.flaky {
		name = fmt.Sprint(name, m.calls)
	}
	kind := "codec"
	if m.badDecl {
		kind = "subtitle"
	}
	return json.Marshal(abi.Declaration{Formats: []abi.FormatDecl{{Key: "f", Name: name, Conditions: []abi.ConditionDecl{{Kind: kind, Values: []string{"h264"}}}}}})
}

var providerSchema = abi.Schema{Fields: []abi.Field{{Key: "name", Type: abi.TypeString, Label: "Name", Default: "Mine"}}}

func TestProfilesCheck(t *testing.T) {
	Profiles(t, &memProvider{}, "mem", providerSchema)
	for name, p := range map[string]*memProvider{"flaky": {flaky: true}, "bad step": {badStep: true}, "bad declaration": {badDecl: true}} {
		if c := Run(name, func(t T) { Profiles(t, p, "mem", providerSchema) }); c.Passed {
			t.Errorf("%s passed", name)
		}
	}
}
