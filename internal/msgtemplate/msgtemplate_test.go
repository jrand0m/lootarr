// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package msgtemplate

import (
	"strings"
	"testing"
)

func TestParseCheckExec(t *testing.T) {
	tpl, err := Parse("t", "[lootarr] {{.Title}} {{join .Files}}")
	if err != nil {
		t.Fatal(err)
	}
	if got := Exec(tpl, map[string]any{"Title": "Imported: X", "Files": []string{"a", "b"}}); got != "[lootarr] Imported: X a, b" {
		t.Fatal(got)
	}
	if err := Check("{{.Title"); err == nil || !strings.Contains(err.Error(), "not a valid message template") {
		t.Fatal(err)
	}
	if err := Check("{{nosuchfunc .X}}"); err == nil {
		t.Fatal("unknown function")
	}
	bad, _ := Parse("b", "{{.Missing.Field}}")
	if got := Exec(bad, struct{}{}); got != "" {
		t.Fatalf("a failing template renders empty: %q", got)
	}
}
