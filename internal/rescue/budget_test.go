// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"testing"
	"time"
)

func TestBudget(t *testing.T) {
	b := DefaultBudget
	if ok, _ := b.Allow(t0, "movie:1", nil); !ok {
		t.Fatal("the first search goes")
	}
	ok, at := b.Allow(t0, "movie:1", []Search{{At: t0.Add(-10 * time.Minute), Item: "movie:1"}})
	if ok || !at.Equal(t0.Add(20*time.Minute)) {
		t.Fatalf("one per item per 30 min: %v %v", ok, at)
	}
	if ok, _ := b.Allow(t0, "movie:1", []Search{{At: t0.Add(-30 * time.Minute), Item: "movie:1"}}); !ok {
		t.Fatal("30 minutes later it goes again")
	}
	if ok, _ := b.Allow(t0, "movie:2", []Search{{At: t0.Add(-time.Minute), Item: "movie:1"}}); !ok {
		t.Fatal("other items are not held back")
	}
	var six []Search
	for i := range 6 {
		six = append(six, Search{At: t0.Add(-time.Duration(50-i) * time.Minute), Item: "tv:" + string(rune('a'+i))})
	}
	ok, at = b.Allow(t0, "movie:9", six)
	if ok || !at.Equal(t0.Add(10*time.Minute)) {
		t.Fatalf("six an hour: %v %v", ok, at)
	}
	seven := append([]Search{{At: t0.Add(-55 * time.Minute), Item: "x"}}, six...)
	if _, at := b.Allow(t0, "movie:9", seven); !at.Equal(t0.Add(10 * time.Minute)) {
		t.Fatalf("with seven, the sixth newest decides: %v", at)
	}
	old := []Search{{At: t0.Add(-time.Hour), Item: "movie:9"}}
	if ok, _ := b.Allow(t0, "movie:9", append(old, six[:5]...)); !ok {
		t.Fatal("searches an hour old are forgotten")
	}
}
