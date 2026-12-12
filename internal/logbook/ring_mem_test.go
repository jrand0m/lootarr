// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"io"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// heapInUse is the live heap after a full collection.
func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// Full recent lines stay within the memory budget of the idle server: after
// 12,000 lines of about 400 bytes the kept ones fill a cap and hold at most
// 5 MiB of heap.
func TestFullRecentLinesStayWithinFiveMiB(t *testing.T) {
	const lines, logged, budget = 10000, 12000, 5 << 20
	pad := strings.Repeat("x", 300)
	before := heapInUse()
	b := New(Options{Stderr: io.Discard, Dir: t.TempDir(), Level: slog.LevelDebug, RecentLines: lines, Files: 0})
	log := b.Logger()
	for i := range logged {
		log.Info("download client answered "+strconv.Itoa(i)+" "+pad, "client", "qbittorrent", "item", i, "took", "125ms")
	}
	grown := int64(heapInUse()) - int64(before)
	got, _, _ := b.Read(Filter{})
	accounted := 0
	for _, l := range got {
		accounted += Cost(l)
	}
	if len(got) < lines && accounted < RecentBytes-Cost(got[0]) {
		t.Fatalf("kept %d lines accounting %d bytes: neither cap is reached", len(got), accounted)
	}
	if !strings.HasPrefix(got[len(got)-1].Message, "download client answered "+strconv.Itoa(logged-1)+" ") {
		t.Fatalf("the newest line is missing: %.40q", got[len(got)-1].Message)
	}
	t.Logf("recent lines: %d kept, %d bytes accounted, heap %d bytes (%.2f MiB)", len(got), accounted, grown, float64(grown)/(1<<20))
	if grown > budget {
		t.Fatalf("recent lines hold %d bytes, budget %d", grown, budget)
	}
	runtime.KeepAlive(b)
}
