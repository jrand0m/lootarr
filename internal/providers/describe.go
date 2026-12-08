// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"fmt"

	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/internal/plugin/schema"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Onboarding limits.
const (
	MaxSteps         = 5
	MaxFieldsPerStep = 4
)

// CheckDescribe validates a describe result against the module's settings
// schema: at most five steps of at most four existing fields, plain text.
func CheckDescribe(d abi.Describe, s abi.Schema) []PathError {
	p := &parser{}
	p.text("dataVersion", d.DataVersion, plaintext.Label)
	o := d.Onboarding
	if o == nil {
		return p.errs
	}
	p.name("onboarding.title", o.Title)
	p.text("onboarding.description", o.Description, plaintext.Description)
	if len(o.Steps) == 0 || len(o.Steps) > MaxSteps {
		p.add("onboarding.steps", "needs 1 to %d steps", MaxSteps)
	}
	for i, st := range o.Steps {
		path := fmt.Sprintf("onboarding.steps.%d", i)
		p.name(path+".title", st.Title)
		p.text(path+".description", st.Description, plaintext.Description)
		if len(st.Fields) == 0 || len(st.Fields) > MaxFieldsPerStep {
			p.add(path+".fields", "needs 1 to %d fields", MaxFieldsPerStep)
		}
		for j, k := range st.Fields {
			if _, ok := schema.FieldOf(s, k); !ok {
				p.add(fmt.Sprintf("%s.fields.%d", path, j), "names no setting (%q)", k)
			}
		}
	}
	return p.errs
}
