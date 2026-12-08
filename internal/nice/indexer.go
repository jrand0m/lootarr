// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"
	"log/slog"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Indexer answers searches from stored answers and stores what the indexer
// it wraps answers. Feeds, tests, capabilities and payloads go straight
// through.
type Indexer struct {
	plugin.Indexer
	Key      domain.ObjectKey
	Store    Store
	Settings func() Settings
	// Swarm refreshes seeder counts of stored answers; nil for indexers whose
	// torrents must not be scraped.
	Swarm func(ctx context.Context, rels []domain.Release) ([]domain.Release, bool)
	Now   func() time.Time
	Log   *slog.Logger
}

// Search answers from a stored answer when one covers the request, else
// asks the indexer and stores its answer.
func (ix Indexer) Search(ctx context.Context, req domain.SearchRequest) ([]domain.Release, error) {
	set := ix.Settings()
	if !set.Enabled {
		return ix.Indexer.Search(ctx, req)
	}
	rep := reportOf(ctx)
	rep.searches.Add(asked(req))
	if !Fresh(ctx) {
		if hit, ok := ix.lookup(ctx, req, set); ok {
			rep.stored.Add(1)
			notice(ctx, hit.entry.StoredAt)
			return ix.serve(ctx, hit, req, set), nil
		}
	}
	rep.sent.Add(1)
	rels, complete, err := ix.ask(ctx, req)
	if err == nil {
		ix.put(ctx, req, rels, complete, set)
	}
	return rels, err
}

// Answers reports whether a search would be answered from a stored answer
// (so it costs no query).
func (ix Indexer) Answers(ctx context.Context, req domain.SearchRequest) bool {
	set := ix.Settings()
	if !set.Enabled || Fresh(ctx) {
		return false
	}
	_, ok := ix.lookup(ctx, req, set)
	return ok
}

// asked counts a search toward Searches: a series-level search (one that
// asks for more than a page) would not run without stored answers.
func asked(req domain.SearchRequest) int64 {
	if req.Limit > 0 {
		return 0
	}
	return 1
}

// hit is a stored answer that covers a request; wider ones are narrowed.
type hit struct {
	entry Entry
	wider bool
}

func (ix Indexer) lookup(ctx context.Context, req domain.SearchRequest, set Settings) (hit, bool) {
	since := ix.Now().Add(-set.KeepResults)
	e, ok, err := ix.Store.Exact(ctx, ix.Key, Key(req), since)
	ix.warn("read a stored answer", err)
	if ok {
		return hit{entry: e}, true
	}
	for _, season := range Wider(req) {
		e, ok, err := ix.Store.Wider(ctx, ix.Key, Scope(req), season, since)
		ix.warn("read a stored answer", err)
		if ok {
			return hit{entry: e, wider: true}, true
		}
	}
	return hit{}, false
}

// serve returns a stored answer's releases for the request, with fresh
// seeder counts when the answer's are old.
func (ix Indexer) serve(ctx context.Context, h hit, req domain.SearchRequest, set Settings) []domain.Release {
	rels := h.entry.Releases
	if now := ix.Now(); ix.Swarm != nil && now.Sub(h.entry.SwarmAt) >= set.RefreshSwarmAfter {
		if fresh, changed := ix.Swarm(ctx, rels); changed {
			rels = fresh
			ix.warn("store fresh seeder counts", ix.Store.Swarm(ctx, ix.Key, h.entry.Key, rels, now))
		}
	}
	if h.wider {
		return Narrow(rels, req.Season, req.Episodes)
	}
	return rels
}

// ask queries the indexer, through its pages when it can say whether the
// answer is complete.
func (ix Indexer) ask(ctx context.Context, req domain.SearchRequest) ([]domain.Release, bool, error) {
	if p, ok := ix.Indexer.(plugin.Pager); ok {
		return p.SearchAll(ctx, req)
	}
	rels, err := ix.Indexer.Search(ctx, req)
	return rels, false, err
}

func (ix Indexer) put(ctx context.Context, req domain.SearchRequest, rels []domain.Release, complete bool, set Settings) {
	now := ix.Now()
	e := Entry{Indexer: ix.Key, Key: Key(req), Scope: Scope(req), Season: req.Season, Narrowed: len(req.Episodes) > 0,
		Complete: complete, StoredAt: now, SwarmAt: now, Releases: rels}
	ix.warn("store an answer", ix.Store.Put(ctx, e, now.Add(-set.KeepResults), set.MaxResults))
}

func (ix Indexer) warn(msg string, err error) {
	if err != nil && ix.Log != nil {
		ix.Log.Warn(msg, "indexer", ix.Key, "err", err)
	}
}

// Vouches reports whether the indexer can say an answer is complete; only
// then can a series-level answer stand in for season searches.
func (ix Indexer) Vouches() bool {
	_, ok := ix.Indexer.(plugin.Pager)
	return ok && ix.Settings().Enabled
}
