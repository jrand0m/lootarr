// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import "testing"

func TestSourceOfFollowsThePrecedence(t *testing.T) {
	cases := []struct {
		cfg  map[string]string
		ov   map[string]string
		want ModeSource
	}{
		{nil, nil, SourceDefault},
		{map[string]string{"r": "live"}, nil, SourceConfig},
		{nil, map[string]string{"rule:r": "live"}, SourceStored},
		{nil, map[string]string{"rule:*": "off"}, SourceStoredAll},
		{nil, map[string]string{"rule:r": "live", "rule:*": "off"}, SourceStored},
		{map[string]string{"r": "off"}, map[string]string{"rule:r": "live", "rule:*": "off"}, SourceConfig},
		{map[string]string{"r": "off"}, map[string]string{"rule:*": "live"}, SourceConfig},
		{map[string]string{"other": "off"}, map[string]string{"rule:other": "live", "kind:r": "live"}, SourceDefault},
	}
	for i, c := range cases {
		if got := SourceOf("r", c.cfg, c.ov); got != c.want {
			t.Errorf("%d: %s, want %s", i, got, c.want)
		}
	}
}
