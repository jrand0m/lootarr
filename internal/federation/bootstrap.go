// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"

	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// Bootstrap: a node joins once, at its first enable. Items whose newest
// user intent (an add, or a change of a top-level setting) is not newer
// than the join were wanted before it joined: with bootstrap "all" they are
// applied and their first searches paced like any other; with "new" they
// are merged (state stays identical everywhere) but not added here until
// someone changes their intent again. Child fields created by metadata
// refreshes on other nodes never count as intent.

// bootstrapNew is the bootstrap that applies only items wanted after the
// join.
const bootstrapNew = "new"

// intentStamp is the newest stamp of a user's intent about the item: its
// add tags and top-level fields (zero when there is none).
func intentStamp(it crdt.Item) crdt.HLC {
	var newest crdt.HLC
	for _, at := range it.Adds {
		newest = later(newest, at)
	}
	for _, f := range topLevel {
		if r, ok := it.Fields[f]; ok {
			newest = later(newest, r.Stamp)
		}
	}
	return newest
}

// beforeJoin reports whether the item was last wanted before this node
// joined.
func (s *Service) beforeJoin(doc crdt.Item) bool {
	return intentStamp(doc).Compare(s.node.join) <= 0
}

// leftOut reports whether the bootstrap keeps an item out of this library.
func (s *Service) leftOut(doc crdt.Item) bool {
	return s.d.Config().Bootstrap == bootstrapNew && s.beforeJoin(doc)
}

// queueFirstSearch queues the first search of an item just added here: one
// wanted before the join is due now, paced with the rest of the library it
// came with; a new one waits for a peer's hint first (worker).
func (s *Service) queueFirstSearch(ctx context.Context, key crdt.ItemKey, doc crdt.Item) error {
	s.wantedArrived()
	if !s.beforeJoin(doc) {
		return s.queueSearch(ctx, key, reasonHintWait)
	}
	if err := s.d.Store.QueueSearch(ctx, store.FedSearch{ItemKey: key.String(), Due: s.clock.Now(), Reason: reasonBootstrap}); err != nil {
		return err
	}
	return s.armSearch(ctx)
}
