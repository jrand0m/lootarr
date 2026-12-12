// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import (
	"strings"
	"testing"
)

func TestEffectiveSettingsOfASection(t *testing.T) {
	e := newEnv(t, nil)
	resp, body := get(t, e, "/api/v1/config/effective?section=automation")
	if resp.StatusCode != 200 || !strings.Contains(body, `"key":"automation.rotation.band","value":"10"`) || strings.Contains(body, "automation.rules") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	for _, q := range []string{"?section=nope", ""} {
		if resp, body := get(t, e, "/api/v1/config/effective"+q); resp.StatusCode != 400 || !strings.Contains(body, `"field":"section"`) {
			t.Errorf("%s: %d %s", q, resp.StatusCode, body)
		}
	}
}
