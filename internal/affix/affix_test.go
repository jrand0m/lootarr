// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package affix

import "testing"

func TestSuffix(t *testing.T) {
	for _, c := range []struct{ s, tail, want string }{
		{"", "/x", ""},
		{"a", "/x", "a/x"},
		{"a", "", "a"},
	} {
		if got := Suffix(c.s, c.tail); got != c.want {
			t.Errorf("Suffix(%q, %q) = %q, want %q", c.s, c.tail, got, c.want)
		}
	}
}
