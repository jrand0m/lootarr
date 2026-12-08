// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import "testing"

func TestPriorityMaxDefaultsAndBounds(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil || c.PriorityMax != 3 {
		t.Fatalf("default %v %d", err, c.PriorityMax)
	}
	for _, v := range []string{"1", "10"} {
		if c, err = Load(inputs([]string{"--automation.priority.max=" + v}, nil, nil), reg); err != nil || c.PriorityMax == 3 {
			t.Fatalf("%s: %v %d", v, err, c.PriorityMax)
		}
	}
	for _, bad := range []string{"0", "11", "x"} {
		if _, err := Load(inputs([]string{"--automation.priority.max=" + bad}, nil, nil), reg); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
