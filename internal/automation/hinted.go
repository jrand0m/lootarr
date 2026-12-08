// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Hinted grabs: a release found elsewhere (another node knows its exact
// payload) is decided by the same engine as any search result and, when
// accepted, grabbed with the payload it came with.

// HintGrab is what a hinted grab adds to a normal one.
type HintGrab struct {
	// Payload is what to add; nil resolves it through the release's indexer.
	Payload *plugin.Payload
	// Replaces is a stalled download this grab supersedes; its queued quality
	// does not count against the release.
	Replaces int64
	// Downloader is the client to use; empty picks the first usable one.
	Downloader domain.ObjectKey
	// Override lets a rejected release through as a grab by hand would:
	// "allowed" goes, "confirm" needs Confirm, "never" is refused.
	Override bool
	Confirm  bool
	// Downgrade is recorded on the grab's decision (a lower quality chosen
	// for this one grab).
	Downgrade *domain.Downgrade
	// Held is the client id of the release when the client already holds
	// it (a grab sent before a restart): it is recorded, not sent again.
	Held string
}

// Errors of a hinted grab and of a search of one indexer.
var (
	ErrHintRejected = errors.New("hinted release rejected")
	ErrNoIndexer    = errors.New("indexer is not running")
)

// HintRejected is ErrHintRejected with the reasons of the decision.
func HintRejected(d domain.Decision) error {
	msgs := make([]string, len(d.Reasons))
	for i, r := range d.Reasons {
		msgs[i] = r.Message
	}
	return fmt.Errorf("%w: %s", ErrHintRejected, strings.Join(msgs, "; "))
}

type replacesKey struct{}

// WithReplaces marks the decisions made under ctx as replacing a download:
// its quality is left out of the queue lookup.
func WithReplaces(ctx context.Context, download int64) context.Context {
	return context.WithValue(ctx, replacesKey{}, download)
}

func replacesOf(ctx context.Context) int64 {
	id, _ := ctx.Value(replacesKey{}).(int64)
	return id
}

type qualityLookup interface {
	QueuedQualities(ctx context.Context, item domain.ItemRef) ([]string, error)
}

type qualityLookupExcept interface {
	QueuedQualitiesExcept(ctx context.Context, item domain.ItemRef, exclude int64) ([]string, error)
}

// QueuedQualities lists the qualities queued for an item, leaving out the
// download ctx says is being replaced (when the queue can tell).
func QueuedQualities(ctx context.Context, q qualityLookup, item domain.ItemRef) ([]string, error) {
	if x, ok := q.(qualityLookupExcept); ok && replacesOf(ctx) != 0 {
		return x.QueuedQualitiesExcept(ctx, item, replacesOf(ctx))
	}
	return q.QueuedQualities(ctx, item)
}

// QueuedAtLeast reports whether a queued quality (a name) is unknown to the
// profile or ranks at least as high as the candidate.
func QueuedAtLeast(p decide.QualityProfile, queued []string, candRank int) bool {
	for _, name := range queued {
		if rank, ok := rankByName(p, name); !ok || rank >= candRank {
			return true
		}
	}
	return false
}

type queryLog interface {
	RecordQuery(ctx context.Context, indexer domain.ObjectKey, at time.Time) error
	Queries(ctx context.Context, indexer domain.ObjectKey, since time.Time) (int, time.Time, error)
}

// QueryAllow checks an indexer's query limit and logs the query; nil when
// the store keeps no query log.
func QueryAllow(st any, now func() time.Time) func(context.Context, Indexer) error {
	log, ok := st.(queryLog)
	if !ok {
		return nil
	}
	return (&Service{d: Deps{Searches: queryOnly{log}, Now: now}}).allow
}

// queryOnly completes the query log into the Searches the limit check takes.
type queryOnly struct{ queryLog }

func (queryOnly) SaveState(context.Context, domain.SearchState) error { return nil }
func (queryOnly) State(context.Context, domain.ItemRef) (domain.SearchState, error) {
	return domain.SearchState{}, nil
}
func (queryOnly) States(context.Context, domain.MediaKind) (map[int64]domain.SearchState, error) {
	return nil, nil
}
func (queryOnly) PruneQueries(context.Context, time.Time) error { return nil }

// lastError remembers why the one indexer asked did not answer.
type lastError struct{ err error }

func (*lastError) Record(any) error                  { return nil }
func (l *lastError) Error(_ string, err error) error { l.err = err; return nil }

// SearchIndexer runs a search request against the running indexer with the
// key, within the gatherer's budget and limit; its failure is the error.
func SearchIndexer(ctx context.Context, g Gatherer, ixs []Indexer, key domain.ObjectKey, req domain.SearchRequest) ([]domain.Release, error) {
	for _, ix := range ixs {
		if ix.Key == key {
			var out []domain.Release
			failure := &lastError{}
			g.Gather(ctx, []Indexer{ix}, req, failure, func(_ Indexer, rels []domain.Release) { out = rels })
			return out, failure.err
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNoIndexer, key)
}

// Hints is a kind's hinted decide and grab. Scope reads (and checks) the
// scope S of a unit U of the kind (a movie, an album, an episode or season
// pack), Decide decides a release within it and Grab adds an accepted one.
type Hints[U, S any] struct {
	Scope  func(context.Context, U) (S, error)
	Decide func(context.Context, S, domain.Release) Decided
	Grab   func(ctx context.Context, sc S, d Decided, origin domain.SearchOrigin, override bool, h HintGrab) (domain.Grab, error)
}

// DecideHinted decides a release for the unit as a search would; replaces is
// a download whose queued quality is ignored (0 = none). Nothing is grabbed.
func (k Hints[U, S]) DecideHinted(ctx context.Context, u U, rel domain.Release, replaces int64) (Decided, error) {
	sc, err := k.Scope(ctx, u)
	if err != nil {
		return Decided{}, err
	}
	return k.Decide(WithReplaces(ctx, replaces), sc, rel), nil
}

// GrabHinted grabs a release for the unit when the decision accepts it (or
// the hint overrides its rejection), with the payload and client the hint
// names. A rejection is ErrHintRejected with its reasons; shadow mode
// records decision.shadowed and returns ErrShadowed.
func (k Hints[U, S]) GrabHinted(ctx context.Context, u U, rel domain.Release, h HintGrab) (domain.Grab, Decided, error) {
	sc, err := k.Scope(ctx, u)
	if err != nil {
		return domain.Grab{}, Decided{}, err
	}
	d := k.Decide(WithReplaces(ctx, h.Replaces), sc, rel)
	if err := hintAllowed(d.Decision, h); err != nil {
		return domain.Grab{}, d, err
	}
	d.Decision.Downgrade = h.Downgrade
	origin, override := domain.OriginAutomatic, !d.Decision.Accepted
	if override {
		origin = domain.OriginInteractive
	}
	g, err := k.Grab(ctx, sc, d, origin, override, h)
	return g, d, err
}

// hintAllowed: an accepted release goes; a rejected one only with an
// override that its decision allows.
func hintAllowed(d domain.Decision, h HintGrab) error {
	if !d.Accepted && !h.Override {
		return HintRejected(d)
	}
	return overrideAllowed(d, h.Confirm)
}

// DecideHinted decides a release for a movie (see Hints.DecideHinted).
func (s *Service) DecideHinted(ctx context.Context, movieID int64, rel domain.Release, replaces int64) (Decided, error) {
	return s.hints().DecideHinted(ctx, movieID, rel, replaces)
}

// GrabHinted grabs a release for a movie (see Hints.GrabHinted).
func (s *Service) GrabHinted(ctx context.Context, movieID int64, rel domain.Release, h HintGrab) (domain.Grab, Decided, error) {
	return s.hints().GrabHinted(ctx, movieID, rel, h)
}

func (s *Service) hints() Hints[int64, domain.Movie] {
	decide := func(ctx context.Context, m domain.Movie, rel domain.Release) Decided {
		return NewDecided(rel, s.decideOne(ctx, m, rel))
	}
	return Hints[int64, domain.Movie]{Scope: s.d.Movies.Get, Decide: decide, Grab: s.grabWith}
}

// SearchOne runs the movie's search request against one indexer instance,
// honouring its query limit.
func (s *Service) SearchOne(ctx context.Context, movieID int64, indexer domain.ObjectKey) ([]domain.Release, error) {
	m, err := s.d.Movies.Get(ctx, movieID)
	if err != nil {
		return nil, err
	}
	return SearchIndexer(ctx, s.gatherer(), s.d.Indexers(), indexer, movies.SearchRequest(m, domain.OriginAutomatic))
}
