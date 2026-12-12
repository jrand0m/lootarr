// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package schema

import (
	"fmt"
	"slices"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// checkVisibleWhen: a condition names an earlier enum or bool field and one
// of its values.
func checkVisibleWhen(c *collector, path string, cond *abi.Condition, earlier map[string]Field) {
	if cond == nil {
		return
	}
	on, ok := earlier[cond.Field]
	switch {
	case !ok:
		c.add(path, "names no earlier field (%q)", cond.Field)
	case on.Type == abi.TypeBool:
		if cond.Equals != "true" && cond.Equals != "false" {
			c.add(path, "must be true or false for %s", on.Key)
		}
	case on.Type == abi.TypeEnum:
		if !slices.ContainsFunc(on.Options, func(o Option) bool { return o.Value == cond.Equals }) {
			c.add(path, "must be one of the options of %s", on.Key)
		}
	default:
		c.add(path, "must name an enum or bool field")
	}
}

// visible reports whether a field shows for these values: no condition, or
// the field it names (its value, else its default) equals the condition.
func visible(s Schema, f Field, values map[string]any) bool {
	if f.VisibleWhen == nil {
		return true
	}
	v, set := values[f.VisibleWhen.Field]
	if !set {
		i := slices.IndexFunc(s.Fields, func(o Field) bool { return o.Key == f.VisibleWhen.Field })
		if i >= 0 {
			v = s.Fields[i].Default
		}
	}
	return fmt.Sprint(v) == f.VisibleWhen.Equals
}
