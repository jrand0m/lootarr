// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

// CapsWait bounds reading an indexer's capabilities before a search.
const CapsWait = 2 * time.Second

// KindError says an indexer was not asked: it serves none of the kind's
// categories.
type KindError struct{ Kind domain.MediaKind }

func (e KindError) Error() string { return "serves no " + string(e.Kind) + " categories" }

// allow is the check before asking an indexer: it must serve the kind (an
// indexer whose capabilities cannot be read is asked anyway), then its
// query limit must have room, which records the query.
func (s *Service) allow(kind domain.MediaKind) func(context.Context, automation.Indexer) error {
	limit := automation.QueryLimit(s.d.Queries, s.d.Now)
	return func(ctx context.Context, ix automation.Indexer) error {
		if kind != "" && !serves(ctx, ix, kind) {
			return KindError{Kind: kind}
		}
		return limit(ctx, ix)
	}
}

func serves(ctx context.Context, ix automation.Indexer, kind domain.MediaKind) bool {
	ctx, cancel := context.WithTimeout(ctx, CapsWait)
	defer cancel()
	caps, err := ix.Impl.Caps(ctx)
	return err != nil || Supports(caps, kind)
}
