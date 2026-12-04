package domain

import "testing"

func TestSearchBundledIsInHistoryAndStreamed(t *testing.T) {
	if EvSearchBundled != "search.bundled" || !EvSearchBundled.Known() || !EvSearchBundled.Persisted() || !EvSearchBundled.Streamed() {
		t.Fatal(EvSearchBundled)
	}
}
