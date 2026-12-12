// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"runtime"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
)

const (
	budgetCycles = 1000
	budgetGrowth = 1 << 20 // bytes of live heap the cycles may leave behind
)

// liveHeap is the live heap after a collection.
func liveHeap() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// cycle adds a client, renames it, removes it and exports the config with
// what is stored, as a user who keeps changing settings would.
func cycle(t *testing.T, h *harness, i int) {
	t.Helper()
	if _, err := h.svc.Create(ctx, "downloadClients", qbit2()); err != nil {
		t.Fatal(err)
	}
	name := []string{"Upstairs", "Downstairs"}[i%2]
	if _, err := h.svc.Update(ctx, "downloadClients", "qbit2", Input{Name: &name}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := h.cfg.WithEntries(h.svc.Entries())
	if len(cfg.ExportYAML(config.ExportOptions{})) == 0 {
		t.Fatal("empty export")
	}
	if err := h.svc.Delete(ctx, "downloadClients", "qbit2"); err != nil {
		t.Fatal(err)
	}
	h.pub.events, h.probed = nil, nil // the bus hands events on; it keeps none
}

func TestRepeatedChangesAndExportsKeepTheHeapFlat(t *testing.T) {
	if testing.Short() {
		t.Skip("budget")
	}
	h := newHarness(t)
	cycle(t, h, 0) // warm caches
	before := liveHeap()
	for i := range budgetCycles {
		cycle(t, h, i)
	}
	if grown := int64(liveHeap()) - int64(before); grown > budgetGrowth {
		t.Fatalf("live heap grew %d bytes over %d cycles; budget %d", grown, budgetCycles, budgetGrowth)
	}
}
