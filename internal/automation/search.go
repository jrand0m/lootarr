// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package automation

import (
	"cmp"
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/queue"
)

// Decided is one release with its full decision (an interactive search row).
type Decided struct {
	Release  domain.Release  `json:"release"`
	Decision domain.Decision `json:"decision"`
	// Swarm (torrents only) and Availability describe the payload for a
	// result card.
	Swarm        *decide.Swarm        `json:"swarm,omitempty"`
	Availability *decide.Availability `json:"availability,omitempty"`
}

// NewDecided pairs a release with its decision and payload facts.
func NewDecided(rel domain.Release, d domain.Decision) Decided {
	a := decide.AvailabilityOf(rel)
	return Decided{Release: rel, Decision: d, Swarm: decide.SwarmOf(rel), Availability: &a}
}

// Summary is the result of one search.
type Summary struct {
	Indexers int `json:"indexers"`
	// Failed, TimedOut, Queued and Skipped count the indexers that ended in
	// each of those source states; Failed is only those that answered with
	// an error.
	Failed   int    `json:"failed"`
	TimedOut int    `json:"timedOut,omitempty"`
	Queued   int    `json:"queued,omitempty"`  // not asked: the next rate-limit slot is past the budget
	Skipped  int    `json:"skipped,omitempty"` // not asked: the query limit is used up
	Releases int    `json:"releases"`
	Accepted int    `json:"accepted"`
	Grabbed  string `json:"grabbed,omitempty"`
	Shadowed string `json:"shadowed,omitempty"` // would have been grabbed (shadow mode)
	// Automation is what automatic search would do with these results and
	// Rejections the most frequent rejection rules (interactive search).
	Automation *Verdict             `json:"automation,omitempty"`
	Rejections []domain.ReasonCount `json:"rejections,omitempty"`
}

// Add folds another search's summary into this one: counts add up, and the
// first grab and shadowed grab are kept.
func (s *Summary) Add(o Summary) {
	s.Indexers += o.Indexers
	s.Failed += o.Failed
	s.TimedOut += o.TimedOut
	s.Queued += o.Queued
	s.Skipped += o.Skipped
	s.Releases += o.Releases
	s.Accepted += o.Accepted
	s.Grabbed = cmp.Or(s.Grabbed, o.Grabbed)
	s.Shadowed = cmp.Or(s.Shadowed, o.Shadowed)
}

// Searched is the result of one or more searches.
type Searched struct {
	Searches int `json:"searches"`
	Summary
}

// Add counts one more search and folds its summary in.
func (s *Searched) Add(o Summary) {
	s.Searches++
	s.Summary.Add(o)
}

// Explain adds to an interactive search's summary what automatic search
// would do with the same results.
func Explain(sum Summary, ds []Decided, mode domain.KindMode) Summary {
	_, sum.Accepted, _ = best(ds)
	v := Outcomes(ds, mode)
	sum.Automation, sum.Rejections = &v, Rejections(ds)
	return sum
}

// DoneFields is the interactive stream's closing summary.
func DoneFields(sum Summary) map[string]any {
	return map[string]any{"indexers": sum.Indexers, "failed": sum.Failed, "timedOut": sum.TimedOut, "queued": sum.Queued, "skipped": sum.Skipped,
		"releases": sum.Releases, "accepted": sum.Accepted,
		"automation": sum.Automation, "rejections": sum.Rejections}
}

// Emitter receives search progress (interactive search streams it).
type Emitter interface {
	Record(v any) error
	Error(source string, err error) error
}

type nopEmitter struct{}

func (nopEmitter) Record(any) error          { return nil }
func (nopEmitter) Error(string, error) error { return nil }

// decideOne evaluates a release for a movie with the lookups the decision engine needs.
func (s *Service) decideOne(ctx context.Context, m domain.Movie, rel domain.Release) domain.Decision {
	profile := movies.ProfileOrDefault(m.ProfileKey)
	e := s.entry(ctx, m)
	c := decide.Context{Now: s.d.Now(), Payload: s.d.Payload}
	var err1, err2, err3 error
	c.Blocklisted, err1 = s.d.Blocklist.Has(ctx, m.Ref(), domain.IdentityOf(rel))
	c.GrabbedBefore, err2 = s.d.Queue.GrabbedBefore(ctx, m.Ref(), rel)
	c.QueuedEqualOrBetter, err3 = s.queuedEqualOrBetter(ctx, m, profile, rel)
	s.warn("decision lookups", errors.Join(err1, err2, err3), "movie", m.ID)
	return movies.Decide(m, movies.DecisionItem(m, profile, e.Current, s.d.Now()), rel, c, nil)
}

// queuedEqualOrBetter answers the queue lookup against the movie's profile.
func (s *Service) queuedEqualOrBetter(ctx context.Context, m domain.Movie, p decide.QualityProfile, rel domain.Release) (bool, error) {
	queued, err := QueuedQualities(ctx, s.d.Queue, m.Ref())
	if err != nil || len(queued) == 0 {
		return false, err
	}
	cand, _ := decide.QualityOf(parse.ParseRelease(rel.Title))
	candRank, _ := p.Rank(cand.ID)
	return QueuedAtLeast(p, queued, candRank), nil
}

func rankByName(p decide.QualityProfile, name string) (int, bool) {
	for _, q := range decide.Ladder() {
		if q.Name == name {
			return p.Rank(q.ID)
		}
	}
	return 0, false
}

// collect queries every indexer with the movie's search request, dedupes,
// decides each release and streams it to em.
func (s *Service) collect(ctx context.Context, m domain.Movie, origin domain.SearchOrigin, em Emitter) ([]Decided, Summary) {
	req := movies.SearchRequest(m, origin)
	var out []Decided
	seen := map[string]bool{}
	sum := s.gatherer().Gather(ctx, s.d.Indexers(), req, em, func(_ Indexer, rels []domain.Release) {
		for _, rel := range rels {
			if key := identityKey(rel); !seen[key] {
				seen[key] = true
				out = append(out, s.decided(ctx, m, rel, em))
			}
		}
	})
	sum.Releases = len(out)
	rels := make([]domain.Release, len(out))
	for i, d := range out {
		rels[i] = d.Release
	}
	s.remember(ctx, rels)
	return out, sum
}

// gatherer searches the indexers within the search budget and their query limits.
func (s *Service) gatherer() Gatherer {
	return Gatherer{Budget: s.d.SearchBudget, Log: s.d.Log, Allow: s.allow}
}

func (s *Service) decided(ctx context.Context, m domain.Movie, rel domain.Release, em Emitter) Decided {
	d := NewDecided(rel, s.decideOne(ctx, m, rel))
	_ = em.Record(d)
	return d
}

func identityKey(r domain.Release) string {
	if r.InfoHash != "" {
		return "h:" + r.InfoHash
	}
	return "id:" + r.ID
}

// best is the top accepted decision after ranking.
func best(ds []Decided) (Decided, int, bool) {
	byID := map[string]Decided{}
	var decisions []domain.Decision
	accepted := 0
	for _, d := range ds {
		byID[d.Decision.ReleaseID] = d
		decisions = append(decisions, d.Decision)
		if d.Decision.Accepted {
			accepted++
		}
	}
	ranked := decide.Rank(decisions)
	if accepted == 0 {
		return Decided{}, 0, false
	}
	return byID[ranked[0].ReleaseID], accepted, true
}

// Search runs an automatic search for one movie and grabs the best accepted
// release; it publishes search.completed.
func (s *Service) Search(ctx context.Context, movieID int64, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.d.Movies.Get(ctx, movieID)
	if err != nil {
		return Summary{}, err
	}
	ds, sum := s.collect(ctx, m, origin, nopEmitter{})
	if top, n, ok := best(ds); ok {
		sum.Accepted = n
		switch _, err := s.grab(ctx, m, top, origin, false, ""); {
		case err == nil:
			sum.Grabbed = top.Release.Title
		case errors.Is(err, ErrShadowed):
			sum.Shadowed = top.Release.Title
		}
	}
	res := domain.SearchEventData{Origin: origin, Indexers: sum.Indexers, Failed: sum.Failed, Releases: sum.Releases,
		Accepted: sum.Accepted, Grabbed: sum.Grabbed, Rejections: Rejections(ds)}
	s.record(ctx, m, res)
	s.publish(domain.EvSearchCompleted, "automation", []domain.EventItem{m.EventItem()}, res)
	return sum, nil
}

// ErrShadowed reports a grab recorded as a decision.shadowed instead of sent.
var ErrShadowed = errors.New("shadow mode: the grab was recorded, not sent")

// searchable refuses automatic searches for a disabled kind, and while its
// storage is away; shadow searches run. Reading what the indexers have by
// hand goes on: only the grab waits.
func (s *Service) searchable() error {
	return domain.MaySearch(domain.KindMovie, s.d.Modes, s.d.Storage)
}

// readable refuses reading releases for a disabled kind.
func (s *Service) readable() error { return s.d.Modes.Usable(domain.KindMovie) }

// grab sends a decided release to the queue. In shadow mode it records the
// would-be grab as decision.shadowed instead.
func (s *Service) grab(ctx context.Context, m domain.Movie, d Decided, origin domain.SearchOrigin, override bool, to domain.ObjectKey) (domain.Grab, error) {
	return s.grabWith(ctx, m, d, origin, override, HintGrab{Downloader: to})
}

// grabWith is grab with what a hinted grab adds.
func (s *Service) grabWith(ctx context.Context, m domain.Movie, d Decided, origin domain.SearchOrigin, override bool, h HintGrab) (domain.Grab, error) {
	to := h.Downloader
	items := []domain.EventItem{m.EventItem()}
	switch mode := s.d.Modes.Of(domain.KindMovie); mode {
	case domain.ModeShadow:
		s.publish(domain.EvDecisionShadowed, actorOf(origin), items, domain.GrabEventData{Release: d.Release, Decision: d.Decision,
			Origin: origin, Override: override, Downloader: to})
		return domain.Grab{}, ErrShadowed
	case domain.ModeDisabled:
		return domain.Grab{}, domain.ModeError{Kind: domain.KindMovie, Mode: mode}
	}
	g, err := s.d.Queue.Grab(ctx, queue.GrabRequest{Kind: domain.KindMovie, Items: items,
		Release: d.Release, Decision: d.Decision, Origin: origin, Override: override, Downloader: to,
		Payload: h.Payload, Replaces: h.Replaces, Held: h.Held})
	if err == nil {
		s.refresh(ctx, m.ID)
	}
	return g, err
}

// Interactive streams every decision for a movie (allowed for unavailable
// movies: the availability reason shows on each row).
func (s *Service) Interactive(ctx context.Context, movieID int64, em Emitter) (Summary, error) {
	if err := s.readable(); err != nil {
		return Summary{}, err
	}
	m, err := s.d.Movies.Get(ctx, movieID)
	if err != nil {
		return Summary{}, err
	}
	ds, sum := s.collect(ctx, m, domain.OriginInteractive, em)
	return Explain(sum, ds, s.d.Modes.Of(domain.KindMovie)), nil
}

// Errors of a manual grab.
var (
	ErrUnknownRelease = errors.New("this release is no longer in the recent search results; search again")
	ErrNeedsConfirm   = errors.New("release was rejected; confirm to grab anyway")
	ErrRefused        = errors.New("release can never be grabbed (safety)")
)

// GrabRelease grabs a release from a recent search by hand: accepted and
// "allowed" overrides go straight through, "confirm" needs confirm=true,
// "never" is refused.
func (s *Service) GrabRelease(ctx context.Context, movieID int64, releaseID string, confirm bool) (domain.Grab, Decided, error) {
	return s.GrabReleaseTo(ctx, movieID, releaseID, confirm, "")
}

// GrabReleaseTo is GrabRelease sent to one download client; an empty key
// picks the first usable client for the release's protocol.
func (s *Service) GrabReleaseTo(ctx context.Context, movieID int64, releaseID string, confirm bool, to domain.ObjectKey) (domain.Grab, Decided, error) {
	m, d, err := s.decideRecent(ctx, movieID, releaseID)
	if err != nil {
		return domain.Grab{}, d, err
	}
	if err := overrideAllowed(d.Decision, confirm); err != nil {
		return domain.Grab{}, d, err
	}
	g, err := s.grab(ctx, m, d, domain.OriginInteractive, !d.Decision.Accepted, to)
	return g, d, err
}

// DecideRelease decides a release from a recent search for a movie exactly
// as a grab of it would, without sending anything.
func (s *Service) DecideRelease(ctx context.Context, movieID int64, releaseID string) (Decided, error) {
	if err := s.readable(); err != nil {
		return Decided{}, err
	}
	_, d, err := s.decideRecent(ctx, movieID, releaseID)
	return d, err
}

// decideRecent looks up the movie and the recent release and decides it.
func (s *Service) decideRecent(ctx context.Context, movieID int64, releaseID string) (domain.Movie, Decided, error) {
	m, err := s.d.Movies.Get(ctx, movieID)
	if err != nil {
		return m, Decided{}, err
	}
	rel, ok, err := s.d.Recent.Get(ctx, releaseID, s.d.Now().Add(-RecentTTL))
	if err != nil {
		return m, Decided{}, err
	}
	if !ok {
		return m, Decided{}, ErrUnknownRelease
	}
	return m, NewDecided(rel, s.decideOne(ctx, m, rel)), nil
}

func actorOf(o domain.SearchOrigin) string {
	if o == domain.OriginInteractive {
		return "user"
	}
	return "automation"
}

func overrideAllowed(d domain.Decision, confirm bool) error {
	switch {
	case d.Accepted:
		return nil
	case d.Override == domain.OverrideNever:
		return ErrRefused
	case d.Override == domain.OverrideConfirm && !confirm:
		return ErrNeedsConfirm
	}
	return nil
}
