// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestSetupWarnings(t *testing.T) {
	roots := []string{"/media/tv", "/media/movies/"}
	cases := []struct {
		name string
		cs   plugin.ClientSetup
		want []string // one substring per expected warning, in order
	}{
		{"clean", plugin.ClientSetup{SavePaths: []string{"/downloads", "/media/tvshows"}}, nil},
		{"removes at a limit", plugin.ClientSetup{RemovesAtLimit: "ratio 2"}, []string{"ratio 2"}},
		{"saves inside a root folder", plugin.ClientSetup{SavePaths: []string{"/downloads", "/media/tv/incoming"}},
			[]string{"/media/tv/incoming"}},
		{"saves into a root folder itself", plugin.ClientSetup{SavePaths: []string{"/media/movies"}}, []string{"/media/movies"}},
		{"both", plugin.ClientSetup{RemovesAtLimit: "ratio 1", SavePaths: []string{"/media/tv"}}, []string{"ratio 1", "/media/tv"}},
	}
	for _, tc := range cases {
		got := SetupWarnings("qB", tc.cs, roots)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: %q, want %d warnings", tc.name, got, len(tc.want))
		}
		for i, w := range tc.want {
			if !strings.Contains(got[i], w) || !strings.Contains(got[i], "qB") {
				t.Errorf("%s: %q lacks %q", tc.name, got[i], w)
			}
		}
	}
}
