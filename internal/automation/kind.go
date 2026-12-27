// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/nice"
)

// KindOps is the search core a media kind's automation (music, TV, books)
// runs on. The kind reads the scope S of one item (an album, a series, a
// book unit), decides a release within it, grabs a decided release and runs
// one automatic search; searching, collecting, deciding lookups, manual
// grabs and monitoring bundles are shared. A field a kind leaves nil is a
// part of the core it does not use.
type KindOps[S any] struct {
	Kind     domain.MediaKind
	Modes    domain.Modes
	Storage  domain.Storage
	Log      *slog.Logger
	Now      func() time.Time
	Indexers func() []Indexer
	Recent   Recent
	// Lock lets one automatic search run at a time.
	Lock sync.Locker
	// Item names the kind's item in log lines ("album", "unit"); Warn logs
	// a failed lookup the kind's way.
	Item string
	Warn func(msg string, err error, args ...any)

	Scope   func(context.Context, int64) (S, error)
	Decide  func(context.Context, S, domain.Release) Decided
	Grab    func(ctx context.Context, sc S, d Decided, origin domain.SearchOrigin, override bool, to domain.ObjectKey) (domain.Grab, error)
	Run     func(context.Context, S, domain.SearchOrigin) Summary
	Request func(S, domain.SearchOrigin) domain.SearchRequest

	// The decision lookups.
	Blocklist interface {
		Has(ctx context.Context, item domain.ItemRef, id domain.ReleaseIdentity) (bool, error)
	}
	Queue   Queue
	Payload decide.PayloadPolicy

	// Bundles: the search of a bundle's ids and where its event goes.
	SearchWanted func(context.Context, []int64) Searched
	Publish      func(domain.EventType, string, []domain.EventItem, any)
}

// Defaulted fills a kind's missing clock and logger, then builds its service.
func Defaulted[T any](now *func() time.Time, log **slog.Logger, build func() T) T {
	if *now == nil {
		*now = time.Now
	}
	if *log == nil {
		*log = slog.Default()
	}
	return build()
}

// usable refuses searches while the kind is disabled; shadow searches run.
func (k KindOps[S]) usable() error { return k.Modes.Usable(k.Kind) }

// Collect queries every indexer within the search budget, dedupes, decides
// each release within the scope and streams it.
func (k KindOps[S]) Collect(ctx context.Context, sc S, req domain.SearchRequest, em Emitter) ([]Decided, Summary) {
	g := Gatherer{Log: k.Log}
	return g.Collect(ctx, k.Indexers(), req, em, k.Recent, func(rel domain.Release) Decided { return k.Decide(ctx, sc, rel) })
}

// Search runs one automatic search for an item and grabs the best release,
// one search at a time.
func (k KindOps[S]) Search(ctx context.Context, id int64, origin domain.SearchOrigin) (Searched, error) {
	var sum Searched
	if err := k.Storage.Check(k.Kind); err != nil {
		return sum, err
	}
	sc, err := k.scope(ctx, id)
	if err == nil {
		guard.Do(k.Lock, func() { sum.Add(k.Run(ctx, sc, origin)) })
	}
	return sum, err
}

// scope is the item's scope once the kind may search.
func (k KindOps[S]) scope(ctx context.Context, id int64) (S, error) {
	if err := k.usable(); err != nil {
		var zero S
		return zero, err
	}
	return k.Scope(ctx, id)
}

// Interactive streams every decision for one item.
func (k KindOps[S]) Interactive(ctx context.Context, id int64, em Emitter) (Summary, error) {
	sc, err := k.scope(ctx, id)
	if err != nil {
		return Summary{}, err
	}
	ds, sum := k.Collect(ctx, sc, k.Request(sc, domain.OriginInteractive), em)
	return Explain(sum, ds, k.Modes.Of(k.Kind)), nil
}

// GrabRelease grabs a release from a recent search by hand for an item,
// sent to one download client (an empty key picks one): the release is
// decided again; accepted and "allowed" overrides go through, "confirm"
// needs confirm, "never" is refused.
func (k KindOps[S]) GrabRelease(ctx context.Context, id int64, releaseID string, confirm bool, to domain.ObjectKey) (domain.Grab, Decided, error) {
	sc, d, err := k.decideRecent(ctx, id, releaseID)
	if err == nil {
		err = overrideAllowed(d.Decision, confirm)
	}
	if err != nil {
		return domain.Grab{}, d, err
	}
	g, err := k.Grab(ctx, sc, d, domain.OriginInteractive, !d.Decision.Accepted, to)
	return g, d, err
}

// DecideRelease decides a release from a recent search for an item exactly
// as a grab of it would, without sending anything.
func (k KindOps[S]) DecideRelease(ctx context.Context, id int64, releaseID string) (Decided, error) {
	if err := k.usable(); err != nil {
		return Decided{}, err
	}
	_, d, err := k.decideRecent(ctx, id, releaseID)
	return d, err
}

// decideRecent looks up the item and the recent release and decides it.
func (k KindOps[S]) decideRecent(ctx context.Context, id int64, releaseID string) (S, Decided, error) {
	sc, err := k.Scope(ctx, id)
	if err != nil {
		return sc, Decided{}, err
	}
	rel, ok := k.Recent.Get(ctx, releaseID)
	if !ok {
		return sc, Decided{}, ErrUnknownRelease
	}
	return sc, k.Decide(ctx, sc, rel), nil
}

// Lookups is the decision context of a release for one item: whether it is
// blocklisted, was grabbed before, and whether a queued download of the item
// is of equal or better quality than cand within profile p.
func (k KindOps[S]) Lookups(ctx context.Context, ref domain.ItemRef, rel domain.Release, p decide.QualityProfile, cand decide.QualityID) decide.Context {
	c := decide.Context{Now: k.Now(), Payload: k.Payload}
	var err1, err2, err3 error
	c.Blocklisted, err1 = k.Blocklist.Has(ctx, ref, domain.IdentityOf(rel))
	c.GrabbedBefore, err2 = k.Queue.GrabbedBefore(ctx, ref, rel)
	c.QueuedEqualOrBetter, err3 = k.queuedAtLeast(ctx, ref, p, cand)
	k.Warn("decision lookups", errors.Join(err1, err2, err3), k.Item, ref.ID)
	return c
}

func (k KindOps[S]) queuedAtLeast(ctx context.Context, ref domain.ItemRef, p decide.QualityProfile, cand decide.QualityID) (bool, error) {
	queued, err := QueuedQualities(ctx, k.Queue, ref)
	if err != nil || len(queued) == 0 {
		return false, err
	}
	candRank, _ := p.Rank(cand)
	return QueuedAtLeast(p, queued, candRank), nil
}

// Bundle searches a monitoring bundle's ids that are still wanted under
// parent, logs what it cost under msg with the parent's and the items' log
// keys, and announces it as search.bundled. Nothing runs without ids or
// while the kind may not search.
func (k KindOps[S]) Bundle(ctx context.Context, parent domain.EventItem, ids []int64, seasons []int, msg, parentKey, itemsKey string) {
	if len(ids) == 0 || domain.MaySearch(k.Kind, k.Modes, k.Storage) != nil {
		return
	}
	ctx, rep := nice.WithReport(ctx)
	sum := k.SearchWanted(ctx, ids)
	data := nice.BundleData(len(ids), seasons, sum.Searches, len(k.Indexers()), rep.Counts())
	attrs := []any{parentKey, parent.Title, itemsKey, data.Items}
	if len(seasons) > 0 {
		attrs = append(attrs, "seasons", data.Seasons)
	}
	k.Log.Info(msg, append(attrs, "searches", data.Searches, "sent", data.Sent, "stored", data.Stored, "withoutStored", data.WithoutStored)...)
	k.Publish(domain.EvSearchBundled, "automation", []domain.EventItem{parent}, data)
}
