package automation

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/httpx"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Search bounds. IndexerBudget is how long one indexer may take to answer
// one search, rate-limit waits included: an indexer that has not answered by
// then ends as timed out, and one whose next rate-limit slot comes later is
// not asked and ends as queued until that slot. SearchDeadline bounds the
// whole search, indexers waiting for their turn included.
const (
	IndexerBudget  = 20 * time.Second
	SearchDeadline = 45 * time.Second
	gatherLimit    = 4 // indexers searched at once
)

// Source states of one indexer in a search.
const (
	SourceQueued  = "queued"  // waiting for a rate-limit slot (Until); final when the slot is past the budget
	SourceOK      = "ok"      // answered (Count releases)
	SourceFailed  = "failed"  // answered with an error (Message)
	SourceTimeout = "timeout" // no answer within the budget
	SourceSkipped = "skipped" // not asked: its query limit is used up
)

// SourceProgress is one indexer's state in a search, streamed as it changes.
type SourceProgress struct {
	Source  domain.ObjectKey `json:"source"`
	State   string           `json:"state"`
	Count   int              `json:"count"`
	Ms      int64            `json:"ms"`
	Until   *time.Time       `json:"until,omitempty"`
	Message string           `json:"message,omitempty"`
	Final   bool             `json:"final"` // the indexer is done; a queued one was not asked
}

// Progress receives per-indexer progress; an Emitter may implement it.
type Progress interface {
	Source(v any) error
}

// Gatherer searches indexers for one request.
type Gatherer struct {
	Budget   time.Duration                        // per indexer; 0 = IndexerBudget
	Deadline time.Duration                        // whole search; 0 = SearchDeadline
	Log      *slog.Logger                         // nil = slog.Default()
	Now      func() time.Time                     // nil = time.Now
	Allow    func(context.Context, Indexer) error // query limit check; nil = none
}

// gatherEvent is one indexer's news: a queued wait or its final answer.
type gatherEvent struct {
	i     int
	until time.Time // a wait for a rate-limit slot, when done is false
	done  bool
	rels  []domain.Release
	err   error
	ms    int64
	late  bool // the budget ran out
}

// Gather searches every indexer in parallel, each within the budget, and
// returns once each has reached a final state. each runs on the caller's
// goroutine for every answer, in arrival order; progress goes to em.
func (g Gatherer) Gather(ctx context.Context, ixs []Indexer, req domain.SearchRequest, em Emitter, each func(Indexer, []domain.Release)) Summary {
	g = g.withDefaults()
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, g.Deadline)
	defer cancel()
	sum := Summary{Indexers: len(ixs)}
	events := make(chan gatherEvent)
	stop := make(chan struct{})
	defer close(stop)
	sem := make(chan struct{}, gatherLimit)
	pending := 0
	for i, ix := range ixs {
		if g.Allow != nil {
			if err := g.Allow(ctx, ix); err != nil {
				sum.Skipped++
				g.finish(em, ix, SourceProgress{State: SourceSkipped, Message: err.Error(), Final: true}, err)
				continue
			}
		}
		pending++
		go g.search(caller, ctx, i, ix, req, sem, events, stop)
	}
	for ; pending > 0; pending-- {
		ev := <-events
		for !ev.done {
			g.queued(em, ixs[ev.i], ev.until)
			ev = <-events
		}
		ix := ixs[ev.i]
		p := g.outcome(ev)
		if p.State != SourceOK {
			sum.Failed++
			g.finish(em, ix, p, ev.err)
			continue
		}
		each(ix, ev.rels)
		g.emit(em, ix, p)
	}
	return sum
}

func (g Gatherer) withDefaults() Gatherer {
	if g.Budget <= 0 {
		g.Budget = IndexerBudget
	}
	if g.Deadline <= 0 {
		g.Deadline = SearchDeadline
	}
	if g.Log == nil {
		g.Log = slog.Default()
	}
	if g.Now == nil {
		g.Now = time.Now
	}
	return g
}

// search runs one indexer's search within the budget and reports its waits
// and its answer. A plugin that ignores its context is left behind at the
// budget so the search still ends. Running out of time counts as a timeout
// unless the caller itself gave up.
func (g Gatherer) search(caller, ctx context.Context, i int, ix Indexer, req domain.SearchRequest, sem chan struct{}, events chan<- gatherEvent, stop <-chan struct{}) {
	send := func(ev gatherEvent) {
		select {
		case events <- ev:
		case <-stop:
		}
	}
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		send(gatherEvent{i: i, done: true, err: ctx.Err(), late: caller.Err() == nil})
		return
	}
	ictx, cancel := context.WithTimeout(ctx, g.Budget)
	defer cancel()
	ictx = httpx.WithQueueNotice(ictx, func(until time.Time) { send(gatherEvent{i: i, until: until}) })
	started := time.Now()
	type answer struct {
		rels []domain.Release
		err  error
	}
	got := make(chan answer, 1)
	go func() {
		rels, err := ix.Impl.Search(ictx, req)
		got <- answer{rels, err}
	}()
	var a answer
	select {
	case a = <-got:
	case <-ictx.Done():
		a = answer{err: ictx.Err()}
	}
	late := a.err != nil && errors.Is(ictx.Err(), context.DeadlineExceeded) && caller.Err() == nil
	send(gatherEvent{i: i, done: true, rels: a.rels, err: a.err, ms: time.Since(started).Milliseconds(), late: late})
}

// outcome is an indexer's final state from its answer (pure apart from the clock).
func (g Gatherer) outcome(ev gatherEvent) SourceProgress {
	p := SourceProgress{Ms: ev.ms, Final: true}
	switch {
	case ev.err == nil:
		p.State, p.Count = SourceOK, len(ev.rels)
	case plugin.KeptBack(ev.err):
		p.State, p.Until, p.Message = SourceQueued, plugin.RetryAt(ev.err, g.Now()), ev.err.Error()
	case ev.late:
		p.State, p.Message = SourceTimeout, "no answer within "+g.Budget.String()
	default:
		p.State, p.Message = SourceFailed, ev.err.Error()
	}
	return p
}

// queued streams and logs a wait for a rate-limit slot.
func (g Gatherer) queued(em Emitter, ix Indexer, until time.Time) {
	g.Log.Info("indexer search queued for a rate-limit slot", "indexer", ix.Key, "until", until.UTC().Format(time.RFC3339))
	g.emit(em, ix, SourceProgress{State: SourceQueued, Until: &until})
}

// finish streams and logs an indexer that ended without results.
func (g Gatherer) finish(em Emitter, ix Indexer, p SourceProgress, err error) {
	args := []any{"indexer", ix.Key, "state", p.State, "cause", err}
	if p.Until != nil {
		args = append(args, "until", p.Until.UTC().Format(time.RFC3339))
		g.Log.Info("indexer search not sent: its next rate-limit slot is past the search budget", args...)
	} else {
		g.Log.Info("indexer search ended without results", args...)
	}
	_ = em.Error(string(ix.Key), errorFor(p, err))
	g.emit(em, ix, p)
}

// errorFor is the error line's text: a timeout names the budget.
func errorFor(p SourceProgress, err error) error {
	if p.State == SourceTimeout {
		return errors.New(p.Message)
	}
	return err
}

func (g Gatherer) emit(em Emitter, ix Indexer, p SourceProgress) {
	if pe, ok := em.(Progress); ok {
		p.Source = ix.Key
		_ = pe.Source(p)
	}
}
