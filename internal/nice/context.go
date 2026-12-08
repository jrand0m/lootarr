// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"
)

type ctxKey int

const (
	freshKey ctxKey = iota
	reportKey
	noticeKey
)

// WithFresh marks a search that must ask the indexers anew (its answers
// replace the stored ones).
func WithFresh(ctx context.Context, fresh bool) context.Context {
	if !fresh {
		return ctx
	}
	return context.WithValue(ctx, freshKey, true)
}

// Fresh reports whether the search must ask the indexers anew.
func Fresh(ctx context.Context) bool { v, _ := ctx.Value(freshKey).(bool); return v }

// Counts are what the indexers were asked during a piece of work.
type Counts struct {
	// Searches are the searches the work ran on all indexers (series-level
	// searches not included); without stored answers each is one search sent
	// per indexer.
	Searches int `json:"searches"`
	// Sent are searches sent to an indexer (a paged answer counts once).
	Sent int `json:"sent"`
	// Stored are searches answered from a stored answer.
	Stored int `json:"stored"`
}

// Report collects Counts for the searches run with its context.
type Report struct {
	searches, sent, stored atomic.Int64
}

// WithReport returns a context whose searches are counted in the report.
func WithReport(ctx context.Context) (context.Context, *Report) {
	r := &Report{}
	return context.WithValue(ctx, reportKey, r), r
}

// Counts returns the counts so far.
func (r *Report) Counts() Counts {
	return Counts{Searches: int(r.searches.Load()), Sent: int(r.sent.Load()), Stored: int(r.stored.Load())}
}

// reportOf is the context's report; a report nobody reads when there is none.
func reportOf(ctx context.Context) *Report {
	if r, ok := ctx.Value(reportKey).(*Report); ok {
		return r
	}
	return &Report{}
}

// WithNotice returns a context whose searches tell fn when the answer they
// used was stored.
func WithNotice(ctx context.Context, fn func(storedAt time.Time)) context.Context {
	return context.WithValue(ctx, noticeKey, fn)
}

func notice(ctx context.Context, at time.Time) {
	if fn, ok := ctx.Value(noticeKey).(func(time.Time)); ok {
		fn(at)
	}
}

// FromRequest is the request's context, fresh when the request asks for it
// with ?fresh=1.
func FromRequest(r *http.Request) context.Context {
	return WithFresh(r.Context(), r.URL.Query().Get("fresh") == "1")
}
