// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import "testing"

func TestFieldErrorNamesTheFieldAndTheProblem(t *testing.T) {
	err := FieldError{Field: "monitor", Msg: "must be one of all, none"}
	if got := err.Error(); got != "monitor: must be one of all, none" {
		t.Fatalf("%q", got)
	}
}
