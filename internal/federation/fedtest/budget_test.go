// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"runtime"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
)

const (
	budgetItems  = 5000
	budgetGrowth = 4 << 20 // bytes of heap an idle hour may add
	budgetStep   = 30 * time.Second
)

// heapInUse is the live heap after a collection.
func heapInUse() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// idleCluster is a node holding budgetItems movies that all three of its
// peers hold too, every node quiet.
func idleCluster(t *testing.T) *fedtest.Harness {
	t.Helper()
	h := fedtest.New(t)
	// Replicated items queue a paced first search; an idle federation is one
	// whose queue has drained.
	h.Configure(func(c *config.Federation) { c.SearchesPerHour = 1_000_000 })
	ids := []string{"a", "b", "c", "d"}
	for _, id := range ids {
		h.Node(id)
	}
	for _, peer := range ids[1:] {
		h.Link("a", peer, domain.KindMovie)
	}
	h.Start()
	for i := 1; i <= budgetItems; i++ {
		_, _, _ = h.N("a").Lib.Movies().Add(bg, movies.AddRequest{TMDBID: int64(i)})
		if i%500 == 0 {
			h.Settle() // the event feeds hold fewer than 5 000 events
		}
	}
	h.Advance(30 * time.Minute) // pushes, hint waits and first searches run out
	return h
}

// A federation with 5 000 replicated items and three idle peers adds at
// most 4 MiB of heap over a simulated hour and arms no timer: its only
// wake-up is the sync round once per sync interval.
func TestIdleFederationStaysWithinTheBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("seeds 5 000 items on four nodes")
	}
	if raceDetector {
		t.Skip("the race detector inflates memory; the budget is measured without it")
	}
	h := idleCluster(t)
	for _, id := range []string{"b", "c", "d"} {
		if rows, _ := h.N(id).Store.Items(bg, "", "", 2*budgetItems); len(rows) != budgetItems {
			t.Fatalf("%s holds %d of %d items", id, len(rows), budgetItems)
		}
	}
	before := heapInUse()
	for elapsed := time.Duration(0); elapsed < time.Hour; elapsed += budgetStep {
		h.Advance(budgetStep)
		if n := h.Clock.Pending(); n != 0 {
			t.Fatalf("%d timers armed %s into the idle hour", n, elapsed)
		}
	}
	grown := int64(heapInUse()) - int64(before)
	t.Logf("heap growth over an idle hour: %d KiB", grown/1024)
	if grown > budgetGrowth {
		t.Fatalf("heap grew %d KiB over an idle hour, budget %d KiB", grown/1024, budgetGrowth/1024)
	}
}
