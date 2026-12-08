// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fold

import "testing"

func TestAccents(t *testing.T) {
	for in, want := range map[string]string{
		"Björk": "Bjork", "Amélie": "Amelie", "Søren Ærø": "Soren Aero", "Straße": "Strasse",
		"Łódź": "Lodz", "Þór": "Thor", "plain": "plain", "日本語": "日本語", "": "",
	} {
		if got := Accents(in); got != want {
			t.Errorf("Accents(%q) = %q, want %q", in, got, want)
		}
	}
}
