package app

import "testing"

func TestLostSinceReportsOnlyGrowth(t *testing.T) {
	if lostSince(3, 3) {
		t.Fatal("an unchanged count means nothing was lost")
	}
	if !lostSince(3, 4) {
		t.Fatal("a larger count means events were lost")
	}
}
