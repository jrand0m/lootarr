package domain

import "testing"

func TestQueueDownplayedIsInHistoryAndStreamed(t *testing.T) {
	if EvQueueDownplayed != "queue.downplayed" || !EvQueueDownplayed.Known() || !EvQueueDownplayed.Persisted() ||
		!EvQueueDownplayed.Streamed() {
		t.Fatal(EvQueueDownplayed)
	}
}
