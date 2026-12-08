// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"os"
	"strings"
	"testing"
)

// The web UI subscribes to streamed events by name, so a streamed type it
// does not list never reaches it (a renamed quality profile kept showing
// its key until a reload).
func TestTheWebUIListensToEveryStreamedEvent(t *testing.T) {
	src, err := os.ReadFile("../../ui/src/app/live.svelte.ts")
	if err != nil {
		t.Skip("web UI sources not present")
	}
	for typ := range eventFlags {
		if typ.Streamed() && !strings.Contains(string(src), "'"+string(typ)+"'") {
			t.Errorf("the web UI does not listen to %s", typ)
		}
	}
}
