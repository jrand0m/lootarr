// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Budget results (arm64 laptop, 5 000 tracked + 10 000 untracked files):
// live heap ≈ 3.6 MiB before the scan; first scan peak ≈ 11 MiB, unchanged
// rescan peak ≈ 11 MiB in ≈ 0.35 s.

// heapPeak runs fn while sampling the live heap (as marked by the last
// collection) and returns the peak.
func heapPeak(fn func()) uint64 {
	var peak atomic.Uint64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
		for {
			metrics.Read(sample)
			if v := sample[0].Value.Uint64(); v > peak.Load() {
				peak.Store(v)
			}
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
	fn()
	close(stop)
	<-done
	return peak.Load()
}

func liveHeap() uint64 {
	sample := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}

func TestScanBudget(t *testing.T) {
	if testing.Short() || raceOn {
		t.Skip("budget")
	}
	f := newFixture(t)
	for i := range 15_000 {
		dir := filepath.Join(f.movies, fmt.Sprintf("Movie %04d (2001)", i/3))
		if i%3 == 0 {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		p := filepath.Join(dir, fmt.Sprintf("part %d.mkv", i%3))
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if i%3 == 0 {
			f.tracked = append(f.tracked, p)
		}
	}
	for i := range 5_000 {
		f.catalog.Movies = append(f.catalog.Movies, domain.Movie{ID: int64(i + 1), Title: fmt.Sprintf("Movie %04d", i), Year: 2001,
			Path: filepath.Join(f.movies, fmt.Sprintf("Movie %04d (2001)", i))})
	}
	runtime.GC()
	base := liveHeap()
	first := heapPeak(f.scan)
	if n := f.bus.Of(domain.EvLibraryScanned)[0].Data.(domain.ScanReport).Unmapped; n != 10_000 {
		t.Fatalf("listed %d", n)
	}
	runtime.GC()
	f.now = f.now.Add(time.Hour)
	start := time.Now()
	again := heapPeak(f.scan)
	took := time.Since(start)
	t.Logf("before %.1f MiB, first scan peak heap %.1f MiB, rescan %.1f MiB in %v", float64(base)/(1<<20), float64(first)/(1<<20), float64(again)/(1<<20), took)
	const limit = 12 << 20
	if first > limit || again > limit {
		t.Errorf("heap over 12 MiB: %d / %d", first, again)
	}
	for _, e := range f.entries()[:50] {
		if !e.LastSeen.Equal(f.now.Add(-time.Hour)) {
			t.Fatalf("an unchanged rescan wrote %s", e.Path)
		}
	}
}
