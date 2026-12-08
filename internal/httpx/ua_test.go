// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package httpx

import "testing"

func TestUserAgentKeepsTheProductTokenAndAppendsAPluginComment(t *testing.T) {
	cases := map[string]string{
		"":                            "lootarr/1.2.3",
		"( https://example.invalid )": "lootarr/1.2.3 ( https://example.invalid )",
		"custom-agent/1":              "custom-agent/1",
	}
	for set, want := range cases {
		if got := userAgent(set, "1.2.3"); got != want {
			t.Errorf("userAgent(%q) = %q, want %q", set, got, want)
		}
	}
}
