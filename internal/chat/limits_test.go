// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import "testing"

func TestLengthIsCountedInUTF16Units(t *testing.T) {
	for s, want := range map[string]int{"": 0, "a": 1, "é": 1, "◧": 1, "🟩": 2, "⏸️": 2, "🟢 k7m2": 7} {
		if got := utf16Len(s); got != want {
			t.Errorf("%q: %d, want %d", s, got, want)
		}
	}
}

func TestTheTelegramLimitsWeDesignAgainst(t *testing.T) {
	if platform.Text != 4096 || platform.Caption != 1024 || platform.RowButtons != 8 || platform.Buttons != 100 || platform.DataBytes != 64 {
		t.Fatalf("%+v", platform)
	}
}
