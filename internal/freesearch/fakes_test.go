// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

var ctx = context.Background()

// fakeIndexer answers searches from a script: releases, an error, a wait
// for a gate or for the search to be given up.
type fakeIndexer struct {
	key   domain.ObjectKey
	rels  []domain.Release
	err   error
	gate  chan struct{} // answer once closed
	hang  bool          // answer only when the context ends
	caps  plugin.Caps
	mu    sync.Mutex
	reqs  []domain.SearchRequest
	ended error // the context's error when a hanging search gave up
}

func (f *fakeIndexer) Test(context.Context) error                { return nil }
func (f *fakeIndexer) Caps(context.Context) (plugin.Caps, error) { return f.caps, nil }
func (f *fakeIndexer) Feed(context.Context, domain.MediaKind, string) ([]domain.Release, string, error) {
	return nil, "", nil
}
func (f *fakeIndexer) Resolve(context.Context, domain.Release) (plugin.Payload, error) {
	return plugin.Payload{}, nil
}

func (f *fakeIndexer) Search(ctx context.Context, req domain.SearchRequest) ([]domain.Release, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	f.mu.Unlock()
	if f.gate != nil {
		<-f.gate
	}
	if f.hang {
		<-ctx.Done()
		f.mu.Lock()
		f.ended = ctx.Err()
		f.mu.Unlock()
		return nil, ctx.Err()
	}
	return f.rels, f.err
}

func (f *fakeIndexer) asked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

// heldBack is a transport error: the request was not sent, the service asked
// to wait until a time.
type heldBack time.Time

func (h heldBack) Error() string        { return "waiting out a rate limit" }
func (h heldBack) HeldUntil() time.Time { return time.Time(h) }

// releases makes n releases of an indexer.
func releases(key string, n int) []domain.Release {
	out := make([]domain.Release, n)
	for i := range out {
		out[i] = domain.Release{ID: fmt.Sprintf("%s:%d", key, i), Title: fmt.Sprintf("Example.Release.%d.1080p.WEB-DL-%s", i, key),
			Protocol: domain.ProtoTorrent, Indexers: []domain.IndexerRef{{Key: domain.ObjectKey(key)}}, DownloadURL: "https://secret.example/" + key}
	}
	return out
}

// line is one written line of a search: its kind and value.
type line struct {
	kind string
	v    any
}

// sink keeps every line; onSource runs for each source line.
type sink struct {
	mu       sync.Mutex
	lines    []line
	onSource func(Outcome)
}

func (s *sink) add(kind string, v any) {
	s.mu.Lock()
	s.lines = append(s.lines, line{kind, v})
	s.mu.Unlock()
}
func (s *sink) Record(v any) error { s.add("record", v); return nil }
func (s *sink) Error(src string, err error) error {
	s.add("error", src+": "+err.Error())
	return nil
}
func (s *sink) Source(v any) error {
	s.add("source", v)
	if s.onSource != nil {
		s.onSource(v.(Outcome))
	}
	return nil
}

// outcomes are the final source lines by indexer.
func (s *sink) outcomes() map[domain.ObjectKey]Outcome {
	out := map[domain.ObjectKey]Outcome{}
	for _, l := range s.lines {
		if o, ok := l.v.(Outcome); ok && o.Final {
			out[o.Source] = o
		}
	}
	return out
}

func (s *sink) records() []Result {
	var out []Result
	for _, l := range s.lines {
		if r, ok := l.v.(Result); ok {
			out = append(out, r)
		}
	}
	return out
}

// index of the first line matching.
func (s *sink) index(match func(line) bool) int {
	for i, l := range s.lines {
		if match(l) {
			return i
		}
	}
	return -1
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func bufLog(b *bytes.Buffer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(b, &slog.HandlerOptions{Level: level}))
}

// ixs turns fakes into the usable indexer list.
func ixs(fs ...*fakeIndexer) []automation.Indexer {
	out := make([]automation.Indexer, len(fs))
	for i, f := range fs {
		out[i] = automation.Indexer{Key: f.key, Impl: f}
	}
	return out
}

// queryLog is an in-memory query log.
type queryLog struct {
	mu sync.Mutex
	at map[domain.ObjectKey][]time.Time
}

func (l *queryLog) RecordQuery(_ context.Context, ix domain.ObjectKey, at time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.at == nil {
		l.at = map[domain.ObjectKey][]time.Time{}
	}
	l.at[ix] = append(l.at[ix], at)
	return nil
}

func (l *queryLog) Queries(_ context.Context, ix domain.ObjectKey, since time.Time) (int, time.Time, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, oldest := 0, time.Time{}
	for _, t := range l.at[ix] {
		if !t.Before(since) {
			if n == 0 {
				oldest = t
			}
			n++
		}
	}
	return n, oldest, nil
}
