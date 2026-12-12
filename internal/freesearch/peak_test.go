// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// discard writes every line as JSON to nowhere, as a client that reads the
// stream would make the server encode it.
type discard struct{}

func (discard) Record(v any) error        { return json.NewEncoder(io.Discard).Encode(v) }
func (discard) Error(string, error) error { return nil }
func (discard) Source(v any) error        { return json.NewEncoder(io.Discard).Encode(v) }

// fullIndexers answer a search that fills the whole search cap.
func fullIndexers() []*fakeIndexer {
	var fs []*fakeIndexer
	for i := range PerSearch / PerIndexer {
		k := fmt.Sprintf("ix%d", i)
		rels := releases(k, PerIndexer)
		for j := range rels {
			rels[j].Title = fmt.Sprintf("Example.Release.Title.%d.2026.2160p.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-GROUP%s", j, k)
			rels[j].InfoHash = fmt.Sprintf("%040d", i*PerIndexer+j)
			rels[j].Categories = []int{2000, 2045}
		}
		fs = append(fs, &fakeIndexer{key: domain.ObjectKey(k), rels: rels})
	}
	return fs
}

// heldAfter runs two full searches (the results cache keeps both) and
// returns the heap the service still holds afterwards, in bytes.
func heldAfter(svc *Service, fs []*fakeIndexer) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range 2 {
		svc.Search(ctx, Query{Text: "example"}, NewRoster(nil, ixs(fs...), nil), discard{})
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(svc)
	if after.HeapInuse < before.HeapInuse {
		return 0
	}
	return after.HeapInuse - before.HeapInuse
}

func TestFullSearchesKeepLittleMemory(t *testing.T) {
	const limit = 8 << 20
	if held := heldAfter(New(Deps{Queries: &queryLog{}, Log: quietLog()}), fullIndexers()); held > limit {
		t.Fatalf("two full searches keep %d bytes; the budget is %d", held, limit)
	}
}

// BenchmarkFreeSearchPeak reports the heap two full searches keep (the
// results cache) and what one search allocates on its way.
func BenchmarkFreeSearchPeak(b *testing.B) {
	fs := fullIndexers()
	var held uint64
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	for range b.N {
		held = max(held, heldAfter(New(Deps{Queries: &queryLog{}, Log: quietLog()}), fs))
	}
	runtime.ReadMemStats(&m1)
	b.ReportMetric(float64(held)/(1<<20), "held-MiB")
	b.ReportMetric(float64(m1.TotalAlloc-m0.TotalAlloc)/float64(2*b.N)/(1<<20), "alloc-MiB/search")
}
