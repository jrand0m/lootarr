// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// A release two indexers return is decided, streamed and remembered once;
// the summary counts the distinct releases.
func TestCollectKeepsEachReleaseOnce(t *testing.T) {
	a, b := rel("Book.A.EPUB", 1e6, 5), rel("Book.B.EPUB", 1e6, 5)
	ixs := []Indexer{
		{Key: "one", Impl: &fakeIndexer{rels: []domain.Release{a, b}}},
		{Key: "two", Impl: &fakeIndexer{rels: []domain.Release{a}}},
	}
	recent := NewRecent(nil, time.Now)
	g := Gatherer{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	var out rows
	var decided []string
	ds, sum := g.Collect(context.Background(), ixs, domain.SearchRequest{}, &out, recent, func(r domain.Release) Decided {
		decided = append(decided, r.Title)
		return Decided{Release: r, Decision: domain.Decision{Accepted: r.Title == a.Title}}
	})
	if len(ds) != 2 || len(decided) != 2 || len(out.recs) != 2 || sum.Releases != 2 || sum.Indexers != 2 {
		t.Fatalf("decided %v, streamed %d, %+v", decided, len(out.recs), sum)
	}
	if got := out.recs[0].(Decided); got.Release.ID != ds[0].Release.ID || !got.Decision.Accepted || ds[1].Decision.Accepted {
		t.Fatalf("streamed %+v, returned %+v", got, ds[0])
	}
	for _, r := range []domain.Release{a, b} {
		if got, ok := recent.Get(context.Background(), r.ID); !ok || got.Title != r.Title {
			t.Fatalf("%s not remembered: %+v %v", r.Title, got, ok)
		}
	}
}
