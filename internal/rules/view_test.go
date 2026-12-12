// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"context"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestReasonOfEachOutcome(t *testing.T) {
	at := time.Date(2026, 4, 2, 9, 30, 0, 0, time.UTC)
	ops := []string{"remove", "blocklist", "search"}
	cases := []struct {
		a    store.RuleAction
		cap  int
		want string
	}{
		{store.RuleAction{Status: "acted", Ops: ops}, 5, "Did: remove, blocklist, search"},
		{store.RuleAction{Status: "would-act", Ops: ops}, 5, "Would do: remove, blocklist, search"},
		{store.RuleAction{Status: "deferred"}, 5, "Left for the next run: this run's cap of 5 was reached"},
		{store.RuleAction{Status: "deferred"}, 0, "Left for the next run: this run's cap was reached"},
		{store.RuleAction{Status: "aborted", Error: "state changed"}, 5, "Left alone: the state changed before acting"},
		{store.RuleAction{Status: "aborted", Error: "covers other items"}, 5, "Left alone: covers other items"},
		{store.RuleAction{Status: "failed", Error: "disk full"}, 5, "Failed: disk full"},
		{store.RuleAction{Status: "undone", UndoneAt: &at}, 5, "Undone on 2 April 2026 at 09:30 UTC"},
		{store.RuleAction{Status: "planned", Ops: ops}, 5, "Acting now: remove, blocklist, search"},
	}
	for _, c := range cases {
		if got := reasonOf(c.a, c.cap); got != c.want {
			t.Errorf("%s: %q, want %q", c.a.Status, got, c.want)
		}
	}
}

func TestLinksOfSubjectAndEvidence(t *testing.T) {
	cases := []struct {
		subject, key string
		evidence     map[string]any
		want         Links
	}{
		{"download", "12", nil, Links{Download: 12}},
		{"download", "x", nil, Links{}},
		{"file", "/m/a.mkv", map[string]any{"item": "movie:4"}, Links{Item: "movie:4"}},
		{"", "k", map[string]any{"download": float64(9), "item": "series:3"}, Links{Download: 9, Item: "series:3"}},
		{"", "k", map[string]any{"download": int64(7)}, Links{Download: 7}},
		{"", "k", map[string]any{"download": 5}, Links{Download: 5}},
		{"", "k", map[string]any{"download": "nope", "item": 3}, Links{}},
		{"", "k", nil, Links{}},
	}
	for i, c := range cases {
		if got := linksOf(c.subject, c.key, c.evidence); got != c.want {
			t.Errorf("%d: %+v, want %+v", i, got, c.want)
		}
	}
}

func TestActionViewsRecomputeUndo(t *testing.T) {
	clock := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	st := testkit.Store(t)
	w := &world{files: map[string]bool{"a": true, "b": true}}
	r := New(st.Rules(), nil, func() time.Time { return clock })
	purge := w.rule(ModeLive, 1)
	purge.Subject = "download"
	_ = r.Register(purge)
	w.files["12"] = true
	acted, _ := r.Apply(ctx, "purge", Candidate{Key: "12", Ops: []string{"delete 12"}})
	other := New(st.Rules(), nil, func() time.Time { return clock })
	gone := w.rule(ModeLive, 0)
	gone.ID = "gone"
	_ = other.Register(gone)
	ghost, _ := other.Apply(ctx, "gone", Candidate{Key: "a", Evidence: map[string]any{"item": "movie:1"}})

	views, next, err := r.ActionViews(ctx, ActionFilter{}, 0, 10)
	if err != nil || next != 0 || len(views) != 2 {
		t.Fatalf("%+v %d %v", views, next, err)
	}
	byID := map[int64]ActionView{views[0].ID: views[0], views[1].ID: views[1]}
	v := byID[acted.ID]
	until := clock.Add(UndoWindow)
	if !v.UndoAvailable || v.UndoUntil == nil || !v.UndoUntil.Equal(until) || !v.RuleKnown || v.Reason != "Did: delete 12" || v.Links.Download != 12 {
		t.Fatalf("acted %+v", v)
	}
	g := byID[ghost.ID]
	if g.UndoAvailable || g.UndoUntil != nil || g.RuleKnown || g.Links.Item != "movie:1" {
		t.Fatalf("gone %+v", g)
	}
	clock = until.Add(time.Millisecond)
	views, _, _ = r.ActionViews(ctx, ActionFilter{Rule: "purge"}, 0, 10)
	if len(views) != 1 || views[0].UndoAvailable || views[0].UndoUntil != nil {
		t.Fatalf("expired %+v", views)
	}
}

func TestActionViewsOfADeferredCandidateNameTheCap(t *testing.T) {
	w := &world{files: map[string]bool{"a": true, "b": true}}
	r, _ := newRunner(t, w.rule(ModeLive, 1))
	if _, err := r.Run(ctx, "purge"); err != nil {
		t.Fatal(err)
	}
	views, _, _ := r.ActionViews(ctx, ActionFilter{Classification: ClassDeferred}, 0, 10)
	if len(views) != 1 || views[0].Reason != "Left for the next run: this run's cap of 1 was reached" || views[0].UndoAvailable {
		t.Fatalf("%+v", views)
	}
}

func TestRunViewsCarryTheirStatus(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	st := testkit.Store(t)
	r := New(st.Rules(), nil, nil)
	_ = r.Register(blockingRule(entered, release))
	interrupted, _ := st.Rules().StartRun(ctx, "slow", "dry-run", time.Now())
	if v, ok, _ := r.FindRun(ctx, interrupted); !ok || v.Status != RunInterrupted {
		t.Fatalf("%+v", v)
	}
	go func() { _, _ = r.Run(ctx, "slow") }()
	<-entered
	if v, _, _ := r.FindRun(ctx, interrupted); v.Status != RunRunning {
		t.Fatalf("unfinished while the rule runs: %+v", v)
	}
	close(release)
	testkit.Eventually(t, time.Second, "run finished", func() bool { return !r.Running("slow") })
	runs, _, err := r.Runs(ctx, "slow", 0, 10)
	if err != nil || len(runs) != 2 || runs[0].Status != RunFinished || runs[1].Status != RunInterrupted {
		t.Fatalf("%+v %v", runs, err)
	}
	last, _ := r.LastRuns(ctx)
	if last["slow"].Status != RunFinished || last["slow"].Counts[ClassWouldAct] != 1 {
		t.Fatalf("%+v", last)
	}
	if _, ok, err := r.FindRun(ctx, 999); ok || err != nil {
		t.Fatal(ok, err)
	}
	acted, err := r.ActedSince(ctx, time.Now().Add(-time.Hour))
	if err != nil || len(acted) != 0 {
		t.Fatal(acted, err)
	}
}

var _ = context.Background
