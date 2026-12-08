// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"testing"
	"time"
)

func TestRepeatedFailuresDefaultsAndOverrides(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := (RepeatedFailures{Limit: 3, Window: 24 * time.Hour}); c.RepeatedFailures != want {
		t.Fatalf("defaults %+v", c.RepeatedFailures)
	}
	c, err = Load(inputs([]string{"--automation.repeatedFailures.limit=0", "--automation.repeatedFailures.window=6h"}, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := (RepeatedFailures{Limit: 0, Window: 6 * time.Hour}); c.RepeatedFailures != want {
		t.Fatalf("overrides %+v", c.RepeatedFailures)
	}
	for _, bad := range []string{"--automation.repeatedFailures.limit=-1", "--automation.repeatedFailures.limit=101",
		"--automation.repeatedFailures.window=0s"} {
		if _, err := Load(inputs([]string{bad}, nil, nil), reg); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
