// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"context"
	"errors"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Sink receives a free search as it runs: one source line per indexer state
// change, one record per release, an error line per indexer that ended
// without results.
type Sink interface {
	Record(v any) error
	Error(source string, err error) error
	Source(v any) error
}

// Summary closes a free search.
type Summary struct {
	Indexers  int
	OK        int
	Skipped   int
	Failed    int
	TimedOut  int
	Releases  int  // distinct releases
	Truncated bool // a cap cut an indexer's answer or the search
}

// Fields is the summary line's content.
func (s Summary) Fields() map[string]any {
	return map[string]any{"indexers": s.Indexers, "ok": s.OK, "skipped": s.Skipped, "failed": s.Failed,
		"timedOut": s.TimedOut, "releases": s.Releases, "truncated": s.Truncated}
}

// Search asks the roster's indexers for the query and streams their
// progress and releases to out as they arrive. Results are kept for a
// decision. Cancelling ctx stops every indexer call.
func (s *Service) Search(ctx context.Context, q Query, r Roster, out Sink) Summary {
	started := s.d.Now()
	s.d.Log.Debug("free search", "text", q.Text, "kind", q.Kind, "categories", q.Categories, "indexers", q.Indexers)
	run := &run{out: out, roster: r, results: s.results, batch: s.results.Start(), cats: q.Categories,
		cause: map[domain.ObjectKey]error{}, kept: map[domain.ObjectKey]int{}, keys: map[string]struct{}{}}
	run.sum.Indexers = r.Len()
	for _, o := range r.Done {
		run.write(o)
	}
	for _, ix := range r.Ask {
		_ = out.Source(Outcome{Source: ix.Key, Name: r.Name(ix.Key), State: StatePending})
	}
	req := domain.SearchRequest{Mode: domain.SearchText, Kind: q.Kind, Text: q.Text, Origin: domain.OriginInteractive}
	g := automation.Gatherer{Budget: s.d.Budget, Log: s.d.Log, Allow: s.allow(q.Kind)}
	g.Gather(ctx, r.Ask, req, run, run.answer)
	sum := run.sum
	sum.Releases = len(run.keys)
	msg := "free search finished"
	if ctx.Err() != nil {
		msg = "free search cancelled"
	}
	s.d.Log.Info(msg, "kind", q.Kind, "indexers", sum.Indexers, "ok", sum.OK, "skipped", sum.Skipped, "failed", sum.Failed,
		"timedOut", sum.TimedOut, "releases", sum.Releases, "truncated", sum.Truncated, "ms", s.d.Now().Sub(started).Milliseconds())
	return sum
}

// run is one free search in progress. The gatherer calls it on the
// search's own goroutine only.
type run struct {
	out     Sink
	roster  Roster
	results *Results
	batch   *batch
	cats    []int
	cause   map[domain.ObjectKey]error // why an indexer ended without results
	kept    map[domain.ObjectKey]int   // releases kept per indexer
	keys    map[string]struct{}
	sum     Summary
}

// answer keeps and streams an indexer's releases in its categories, within
// the caps.
func (r *run) answer(ix automation.Indexer, rels []domain.Release) {
	rels = FilterCategories(rels, r.cats)
	if len(rels) > PerIndexer {
		rels, r.sum.Truncated = rels[:PerIndexer], true
	}
	ref := domain.IndexerRef{Key: ix.Key, Name: r.roster.Name(ix.Key)}
	for _, rel := range rels {
		if !r.results.Put(r.batch, rel) {
			r.sum.Truncated = true
			break
		}
		key := automation.IdentityKey(rel)
		r.keys[key] = struct{}{}
		r.kept[ix.Key]++
		_ = r.out.Record(Result{Key: key, Release: rel, Indexer: ref})
	}
}

func (r *run) Record(v any) error { return r.out.Record(v) }

// Error notes why an indexer ended without results and writes the error line.
func (r *run) Error(source string, err error) error {
	r.cause[domain.ObjectKey(source)] = err
	return r.out.Error(source, err)
}

// Source turns the gatherer's progress into the indexer's outcome.
func (r *run) Source(v any) error {
	p, _ := v.(automation.SourceProgress)
	o := outcomeOf(p, r.cause[p.Source], r.kept[p.Source])
	o.Name = r.roster.Name(p.Source)
	return r.write(o)
}

// write streams an outcome and counts a final one.
func (r *run) write(o Outcome) error {
	if o.Final {
		r.sum.count(o.State)
	}
	return r.out.Source(o)
}

func (s *Summary) count(state string) {
	switch state {
	case StateOK:
		s.OK++
	case StateSkipped:
		s.Skipped++
	case StateTimeout:
		s.TimedOut++
	default:
		s.Failed++
	}
}

// outcomeOf maps an indexer's progress, the error it ended with and the
// releases kept from it onto its outcome: a final wait for a rate-limit
// slot is a skip, and a skip or failure says why.
func outcomeOf(p automation.SourceProgress, cause error, kept int) Outcome {
	o := Outcome{Source: p.Source, State: p.State, Until: p.Until, Ms: p.Ms, Message: p.Message, Final: p.Final}
	switch p.State {
	case automation.SourceOK:
		o.Count = kept
	case automation.SourceQueued:
		if p.Final {
			o.State, o.Reason = StateSkipped, ReasonRateLimit
		}
	case automation.SourceSkipped:
		o.Reason, o.Until = skipReason(cause)
	case automation.SourceFailed:
		o.ErrorClass = string(plugin.ClassOf(cause))
	}
	return o
}

// skipReason reads why the check before asking refused an indexer.
func skipReason(err error) (string, *time.Time) {
	var le automation.LimitError
	if errors.As(err, &le) {
		return ReasonQueryLimit, &le.Resets
	}
	var ke KindError
	if errors.As(err, &ke) {
		return ReasonKind, nil
	}
	return "", nil
}
