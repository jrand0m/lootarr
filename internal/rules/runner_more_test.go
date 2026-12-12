// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestEventsCarryTheRunID(t *testing.T) {
	w := &world{files: map[string]bool{"a": true}}
	r, rec := newRunner(t, w.rule(ModeLive, 0))
	if _, err := r.Run(ctx, "purge"); err != nil {
		t.Fatal(err)
	}
	acts, _, _ := r.Actions(ctx, 0, 1)
	acted := rec.Of(domain.EvRuleActed)[0].Data.(domain.RuleEventData)
	done := rec.Of(domain.EvRuleRunCompleted)[0].Data.(domain.RuleEventData)
	if acted.RunID == 0 || acted.RunID != acts[0].RunID || done.RunID != acts[0].RunID {
		t.Fatalf("acted %d done %d stored %d", acted.RunID, done.RunID, acts[0].RunID)
	}
}

// blockingRule's Find waits until release is closed.
func blockingRule(entered chan<- struct{}, release <-chan struct{}) Rule {
	return Rule{ID: "slow", Mode: ModeDryRun,
		Find: func(context.Context) ([]Candidate, error) {
			entered <- struct{}{}
			<-release
			return []Candidate{{Key: "x", Ops: []string{"delete x"}}}, nil
		},
		Act: func(context.Context, Candidate) (string, error) { return "", nil }}
}

func TestRunningWhileARunIsInside(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	r, _ := newRunner(t, blockingRule(entered, release))
	if r.Running("slow") {
		t.Fatal("running before any run")
	}
	done := make(chan map[string]int)
	go func() { c, _ := r.Run(ctx, "slow"); done <- c }()
	<-entered
	if !r.Running("slow") || r.Running("other") {
		t.Fatal("running during the run")
	}
	r.SetModes(map[string]Mode{"slow": ModeLive}) // changed mid-run
	close(release)
	if c := <-done; c[ClassWouldAct] != 1 {
		t.Fatalf("the run keeps its mode: %v", c)
	}
	if r.Running("slow") {
		t.Fatal("still running after the run")
	}
	go func() { <-entered }()
	if c, _ := r.Run(ctx, "slow"); c[ClassActed] != 1 {
		t.Fatalf("next run in the new mode: %v", c)
	}
}

func TestRulesListsTheRegisteredRules(t *testing.T) {
	w := &world{files: map[string]bool{}}
	purge := w.rule(ModeDryRun, 3)
	purge.Description, purge.Subject = "Deletes old files", "file"
	event := Rule{ID: "onevent", Description: "Removes a download", Mode: ModeLive, Subject: "download", Trigger: "when a copy arrives",
		Act: func(context.Context, Candidate) (string, error) { return "", nil }}
	r, _ := newRunner(t, purge, event)
	r.SetModes(map[string]Mode{"purge": ModeOff})
	got := r.Rules()
	want := []RuleInfo{
		{ID: "onevent", Description: "Removes a download", Default: ModeLive, Mode: ModeLive, Subject: "download", Trigger: "when a copy arrives"},
		{ID: "purge", Description: "Deletes old files", Default: ModeDryRun, Mode: ModeOff, Cap: 3, Reversible: true, Subject: "file"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("%+v", got)
	}
	if info, ok := r.Info("purge"); !ok || info != want[1] {
		t.Fatalf("%+v %v", info, ok)
	}
	if ids := r.IDs(); len(ids) != 2 || ids[0] != "onevent" || ids[1] != "purge" {
		t.Fatal(ids)
	}
	if _, ok := r.Info("nope"); ok {
		t.Fatal("unknown rule")
	}
}

func TestUndoByRecordsTheActor(t *testing.T) {
	w := &world{files: map[string]bool{"a": true, "b": true}}
	r, rec := newRunner(t, w.rule(ModeLive, 0))
	a, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	b, _ := r.Apply(ctx, "purge", Candidate{Key: "b"})
	if _, err := r.UndoBy(ctx, a.ID, "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Undo(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	undone := rec.Of(domain.EvRuleUndone)
	if len(undone) != 2 || undone[0].Actor != "user" || undone[1].Actor != "automation" {
		t.Fatalf("%+v", undone)
	}
	if d := undone[0].Data.(domain.RuleEventData); d.ActionID != a.ID || d.RunID != a.RunID {
		t.Fatalf("%+v", d)
	}
}

func refusal(t *testing.T, err error) *UndoError {
	t.Helper()
	var ue *UndoError
	if !errors.As(err, &ue) {
		t.Fatalf("not a refusal: %v", err)
	}
	return ue
}

func TestUndoRefusalsSayWhy(t *testing.T) {
	clock := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	st := testkit.Store(t)
	w := &world{files: map[string]bool{"a": true, "b": true, "c": true}}
	r := New(st.Rules(), &testkit.Recorder{}, func() time.Time { return clock })
	noUndo := Rule{ID: "oneway", Mode: ModeLive, Act: func(context.Context, Candidate) (string, error) { return "p", nil }}
	dry := w.rule(ModeDryRun, 0)
	dry.ID = "dry"
	for _, rule := range []Rule{w.rule(ModeLive, 0), noUndo, dry} {
		_ = r.Register(rule)
	}
	acted, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	old, _ := r.Apply(ctx, "purge", Candidate{Key: "b"})
	oneway, _ := r.Apply(ctx, "oneway", Candidate{Key: "k"})
	would, _ := r.Apply(ctx, "dry", Candidate{Key: "c"})
	if _, err := r.UndoBy(ctx, acted.ID, "user"); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(UndoWindow + time.Millisecond)
	// an action of a rule nobody registers any more
	other := New(st.Rules(), nil, func() time.Time { return clock })
	gone := w.rule(ModeLive, 0)
	gone.ID = "gone"
	_ = other.Register(gone)
	w.files["d"] = true
	ghost, _ := other.Apply(ctx, "gone", Candidate{Key: "d"})
	cases := []struct {
		id      int64
		reason  string
		message string
	}{
		{would.ID, ReasonNotActed, "This action did nothing to undo."},
		{acted.ID, ReasonAlreadyUndone, "This action was already undone."},
		{oneway.ID, ReasonNotReversible, "This rule's actions cannot be undone."},
		{old.ID, ReasonExpired, "The 30-day undo window closed on 31 March 2026."},
		{ghost.ID, ReasonRuleGone, "The rule that did this is no longer available."},
	}
	for _, c := range cases {
		_, err := r.UndoBy(ctx, c.id, "user")
		ue := refusal(t, err)
		if ue.Reason != c.reason || ue.Message != c.message || err.Error() != c.message || !errors.Is(err, ErrNoUndo) {
			t.Errorf("%d: %+v", c.id, ue)
		}
	}
}

func TestUndoFailureKeepsTheAction(t *testing.T) {
	w := &world{files: map[string]bool{"a": true}}
	rule := w.rule(ModeLive, 0)
	rule.Undo = func(context.Context, string) error { return errors.New("a file already exists at /m/a") }
	r, rec := newRunner(t, rule)
	a, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	_, err := r.UndoBy(ctx, a.ID, "user")
	ue := refusal(t, err)
	if ue.Reason != ReasonUndoFailed || ue.Message != "a file already exists at /m/a" || errors.Is(err, ErrNoUndo) {
		t.Fatalf("%+v", ue)
	}
	views, _, _ := r.ActionViews(ctx, ActionFilter{}, 0, 10)
	if views[0].Status != "acted" || !views[0].UndoAvailable || len(rec.Of(domain.EvRuleUndone)) != 0 {
		t.Fatalf("%+v", views[0])
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatal(err)
	}
}

func TestRunningUntilTheLastOverlappingRunEnds(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	r, _ := newRunner(t, blockingRule(entered, release))
	done := make(chan struct{})
	for range 2 {
		go func() { _, _ = r.Run(ctx, "slow"); done <- struct{}{} }()
		<-entered
	}
	release <- struct{}{}
	<-done
	if !r.Running("slow") {
		t.Fatal("one run is still inside")
	}
	release <- struct{}{}
	<-done
	if r.Running("slow") {
		t.Fatal("both runs ended")
	}
}

func TestOnlyAnActedActionWithItsTimeCanBeUndone(t *testing.T) {
	at := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	rule := Rule{ID: "r", Undo: func(context.Context, string) error { return nil }}
	for _, a := range []store.RuleAction{
		{Status: "failed", ActedAt: &at, Undo: "u"},
		{Status: "acted", Undo: "u"},
	} {
		if e := undoRefusal(a, rule, true, at); e == nil || e.Reason != ReasonNotActed {
			t.Errorf("%+v: %+v", a, e)
		}
	}
	if e := undoRefusal(store.RuleAction{Status: "acted", ActedAt: &at, Undo: "u"}, rule, true, at); e != nil {
		t.Fatal(e)
	}
}
