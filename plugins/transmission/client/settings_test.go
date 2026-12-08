// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package client

import "testing"

func TestSettingsRequiredAndDefaults(t *testing.T) {
	by := map[string]Field{}
	for _, f := range Settings() {
		by[f.Key] = f
	}
	if !by[KeyURL].Required || by[KeyUsername].Required {
		t.Errorf("required: url %v username %v", by[KeyURL].Required, by[KeyUsername].Required)
	}
	if by[KeyAddPaused].Default != false {
		t.Errorf("addPaused default %v", by[KeyAddPaused].Default)
	}
}
