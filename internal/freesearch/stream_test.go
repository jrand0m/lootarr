// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/indexers"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestSearchStreamsEveryIndexerAsItAnswers(t *testing.T) {
	st := testkit.Store(t)
	now := time.Now().Truncate(time.Millisecond)
	gate := make(chan struct{})
	fast := &fakeIndexer{key: "fast", rels: append(releases("fast", 2), domain.Release{ID: "fast:tv", Title: "Example.Show.S01E01", Categories: []int{5040}})}
	fast.rels[0].InfoHash, fast.rels[0].Categories = "ab12", []int{2040}
	slowpoke := &fakeIndexer{key: "slowpoke", rels: releases("slowpoke", 1), gate: gate}
	broken := &fakeIndexer{key: "broken", err: plugin.Errorf(plugin.ClassParse, "garbled results page")}
	limited := &fakeIndexer{key: "limited", rels: releases("limited", 1)}
	keptback := &fakeIndexer{key: "keptback", err: heldBack(now.Add(time.Hour))}
	bookless := &fakeIndexer{key: "bookless", caps: plugin.Caps{Categories: map[int]string{5000: "TV"}}}
	sleeper := &fakeIndexer{key: "sleeper", hang: true}
	all := []*fakeIndexer{fast, slowpoke, broken, limited, keptback, bookless, sleeper}
	usable := ixs(all...)
	usable[3].Limit = automation.Limit{Queries: 1, Per: time.Hour}
	_ = st.Searches().RecordQuery(ctx, "limited", now.Add(-time.Minute))
	var rows []indexers.Row
	for _, f := range all {
		rows = append(rows, indexers.Row{Key: f.key, Name: strings.ToUpper(string(f.key[:1])) + string(f.key[1:]), Enabled: true, Running: true})
	}
	rows = append(rows, indexers.Row{Key: "off", Name: "Off"})
	var logs bytes.Buffer
	svc := New(Deps{Queries: st.Searches(), Budget: 300 * time.Millisecond, Log: bufLog(&logs, slog.LevelInfo)})
	out := &sink{onSource: func(o Outcome) {
		if o.Source == "fast" && o.State == StateOK {
			close(gate) // the slow indexer answers only after the fast one is shown
		}
	}}
	q := Query{Text: "Secret Title Words", Kind: domain.KindMovie, Categories: []int{2000}}
	sum := svc.Search(ctx, q, NewRoster(rows, usable, nil), out)

	first := out.lines[0].v.(Outcome)
	if first.Source != "off" || first.State != StateSkipped || first.Reason != ReasonDisabled || !first.Final {
		t.Fatalf("roster skips come first: %+v", first)
	}
	for i, f := range all {
		if o := out.lines[1+i].v.(Outcome); o.Source != f.key || o.State != StatePending || o.Final || o.Name == "" {
			t.Fatalf("every asked indexer starts pending: %+v", o)
		}
	}
	got := out.outcomes()
	want := map[domain.ObjectKey]struct{ state, reason string }{
		"fast": {StateOK, ""}, "slowpoke": {StateOK, ""}, "broken": {StateFailed, ""}, "limited": {StateSkipped, ReasonQueryLimit},
		"keptback": {StateSkipped, ReasonRateLimit}, "bookless": {StateSkipped, ReasonKind}, "sleeper": {StateTimeout, ""}, "off": {StateSkipped, ReasonDisabled},
	}
	for k, w := range want {
		if o := got[k]; o.State != w.state || o.Reason != w.reason {
			t.Errorf("%s: %+v", k, o)
		}
	}
	if o := got["fast"]; o.Count != 2 || o.Name != "Fast" {
		t.Errorf("the count is what was kept after the category filter: %+v", o)
	}
	if o := got["broken"]; o.ErrorClass != string(plugin.ClassParse) || !strings.Contains(o.Message, "garbled") {
		t.Errorf("a failure names its class: %+v", o)
	}
	if o := got["limited"]; o.Until == nil || !o.Until.Equal(now.Add(-time.Minute).Add(time.Hour)) {
		t.Errorf("a query limit says when it resets: %+v", o)
	}
	if o := got["keptback"]; o.Until == nil || !o.Until.Equal(now.Add(time.Hour)) {
		t.Errorf("a rate limit says until when: %+v", o)
	}
	if limited.asked() != 0 || bookless.asked() != 0 {
		t.Error("skipped indexers are not asked")
	}
	fastOK := out.index(func(l line) bool { o, ok := l.v.(Outcome); return ok && o.Source == "fast" && o.State == StateOK })
	fastRec := out.index(func(l line) bool { r, ok := l.v.(Result); return ok && r.Indexer.Key == "fast" })
	slowRec := out.index(func(l line) bool { r, ok := l.v.(Result); return ok && r.Indexer.Key == "slowpoke" })
	if fastRec < 0 || fastRec > fastOK || slowRec < fastOK {
		t.Errorf("records come before their indexer's ok and the fast one before the slow one: %d %d %d", fastRec, fastOK, slowRec)
	}
	if out.index(func(l line) bool { s, ok := l.v.(string); return ok && strings.HasPrefix(s, "broken: ") }) < 0 {
		t.Error("an indexer that ended without results writes an error line")
	}
	recs := out.records()
	if len(recs) != 3 || recs[0].Key != "h:ab12" || recs[1].Key != "id:fast:1" || recs[0].Indexer.Name != "Fast" {
		t.Fatalf("records are keyed by identity and carry their indexer: %+v", recs)
	}
	if req := fast.reqs[0]; req.Mode != domain.SearchText || req.Text != q.Text || req.Kind != domain.KindMovie ||
		req.Origin != domain.OriginInteractive || req.Limit != 0 {
		t.Errorf("the request: %+v", req)
	}
	if n, _, _ := st.Searches().Queries(ctx, "fast", now.Add(-time.Hour)); n != 1 {
		t.Errorf("the query counts against the indexer's limit: %d", n)
	}
	if sum != (Summary{Indexers: 8, OK: 2, Skipped: 4, Failed: 1, TimedOut: 1, Releases: 3}) {
		t.Errorf("summary %+v", sum)
	}
	if _, ok := svc.results.Get("fast:0"); !ok {
		t.Error("the results are kept for a decision")
	}
	text := logs.String()
	if !strings.Contains(text, "free search finished") || !strings.Contains(text, "releases=3") || strings.Contains(text, "Secret") {
		t.Errorf("one info line with the counts and without the search text: %s", text)
	}
}

func TestSearchCapsEachIndexerAndTheWholeSearch(t *testing.T) {
	var fs []*fakeIndexer
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		fs = append(fs, &fakeIndexer{key: domain.ObjectKey(k), rels: releases(k, PerIndexer+50)})
	}
	svc := New(Deps{Queries: &queryLog{}, Log: quietLog()})
	out := &sink{}
	sum := svc.Search(ctx, Query{Text: "x"}, NewRoster(nil, ixs(fs...), nil), out)
	if n := len(out.records()); n != PerSearch || sum.Releases != PerSearch || !sum.Truncated {
		t.Fatalf("records %d, %+v", n, sum)
	}
	for _, o := range out.outcomes() {
		if o.Count > PerIndexer {
			t.Fatalf("an indexer keeps at most %d: %+v", PerIndexer, o)
		}
	}
	out = &sink{}
	if sum := svc.Search(ctx, Query{Text: "x"}, NewRoster(nil, ixs(fs[0]), nil), out); sum.Releases != PerIndexer || !sum.Truncated {
		t.Fatalf("one indexer over its cap: %+v", sum)
	}
	full := &fakeIndexer{key: "full", rels: releases("full", PerIndexer)}
	if sum := svc.Search(ctx, Query{Text: "x"}, NewRoster(nil, ixs(full), nil), &sink{}); sum.Truncated || sum.Releases != PerIndexer {
		t.Fatalf("an indexer at its cap keeps everything: %+v", sum)
	}
	small := &fakeIndexer{key: "small", rels: releases("small", 3)}
	if sum := svc.Search(ctx, Query{Text: "x"}, NewRoster(nil, ixs(small), nil), &sink{}); sum.Truncated || sum.Releases != 3 {
		t.Fatalf("nothing cut: %+v", sum)
	}
}

func TestLeavingCancelsEverySearch(t *testing.T) {
	hang := &fakeIndexer{key: "hang", hang: true}
	other := &fakeIndexer{key: "other", hang: true}
	var logs bytes.Buffer
	svc := New(Deps{Queries: &queryLog{}, Log: bufLog(&logs, slog.LevelDebug)})
	c, cancel := context.WithCancel(ctx)
	done := make(chan Summary)
	go func() {
		done <- svc.Search(c, Query{Text: "words to find"}, NewRoster(nil, ixs(hang, other), nil), &sink{})
	}()
	testkit.Eventually(t, 5*time.Second, "both indexers are asked", func() bool { return hang.asked() == 1 && other.asked() == 1 })
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the search did not end")
	}
	testkit.Eventually(t, time.Second, "every indexer call ends", func() bool {
		hang.mu.Lock()
		defer hang.mu.Unlock()
		other.mu.Lock()
		defer other.mu.Unlock()
		return hang.ended != nil && other.ended != nil
	})
	if text := logs.String(); !strings.Contains(text, "free search cancelled") || strings.Contains(text, "free search finished") ||
		!strings.Contains(text, "words to find") {
		t.Fatalf("a cancelled search says so; the text is at debug only: %s", text)
	}
}
