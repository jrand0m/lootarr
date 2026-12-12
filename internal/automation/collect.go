// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Collect queries every indexer within the search budget and keeps each
// release once, however many indexers return it: it remembers the release
// for a later grab by hand, decides it and streams the decision.
func (g Gatherer) Collect(ctx context.Context, ixs []Indexer, req domain.SearchRequest, em Emitter, recent Recent,
	decide func(domain.Release) Decided) ([]Decided, Summary) {
	var out []Decided
	seen := map[string]bool{}
	sum := g.Gather(ctx, ixs, req, em, func(_ Indexer, rels []domain.Release) {
		for _, rel := range rels {
			if key := identityKey(rel); !seen[key] {
				seen[key] = true
				_ = recent.Put(ctx, rel)
				d := decide(rel)
				_ = em.Record(d)
				out = append(out, d)
			}
		}
	})
	sum.Releases = len(out)
	return out, sum
}
