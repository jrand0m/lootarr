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
