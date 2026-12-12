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

// clocked is a runner on a fake clock with the world's live rule.
func clocked(t *testing.T, w *world, rules ...Rule) (*Runner, *testkit.Recorder, *time.Time) {
	t.Helper()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rec := &testkit.Recorder{}
	r := New(testkit.Store(t).Rules(), rec, func() time.Time { return clock })
	for _, rule := range append([]Rule{w.rule(ModeLive, 0)}, rules...) {
		if err := r.Register(rule); err != nil {
			t.Fatal(err)
		}
	}
	return r, rec, &clock
}

func TestRestoreReversesAfterTheUndoWindow(t *testing.T) {
	w := &world{files: map[string]bool{"a": true}}
	r, rec, clock := clocked(t, w)
	a, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	*clock = clock.Add(31 * 24 * time.Hour)
	if _, err := r.Undo(ctx, a.ID); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("undo past its window: %v", err)
	}
	got, err := r.Restore(ctx, a.ID, "user")
	if err != nil || got.Status != "undone" || got.UndoneAt == nil || got.UndoAvailable || !w.files["a"] {
		t.Fatalf("restore: %+v %v (file back %v)", got, err, w.files["a"])
	}
	evs := rec.Of(domain.EvRuleUndone)
	if len(evs) != 1 || evs[0].Actor != "user" || evs[0].Data.(domain.RuleEventData).ActionID != a.ID {
		t.Fatalf("events: %+v", evs)
	}
	if _, err := r.Restore(ctx, a.ID, "user"); !errors.Is(err, ErrNoUndo) {
		t.Errorf("restored twice: %v", err)
	}
}

func TestRestoreRefusals(t *testing.T) {
	w := &world{files: map[string]bool{"a": true, "b": true, "boom": true}}
	act := func(context.Context, Candidate) (string, error) { return "p", nil }
	r, _, _ := clocked(t, w, Rule{ID: "noundo", Mode: ModeLive, Act: act})
	noUndo, _ := r.Apply(ctx, "noundo", Candidate{Key: "k"})
	failed, _ := r.Apply(ctx, "purge", Candidate{Key: "boom"})
	purged, _ := r.Apply(ctx, "purge", Candidate{Key: "b"})
	if err := r.MarkPurged(ctx, purged.ID); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]int64{"no undo": noUndo.ID, "failed": failed.ID, "purged": purged.ID} {
		if _, err := r.Restore(ctx, id, "user"); !errors.Is(err, ErrNoUndo) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.Restore(ctx, 999, "user"); !errors.Is(err, ErrUnknownRule) || !strings.Contains(err.Error(), "no action 999") {
		t.Errorf("unknown id: %v", err)
	}
}

func TestRestoreKeepsTheActionWhenTheUndoFails(t *testing.T) {
	w := &world{files: map[string]bool{"a": true}}
	broken := w.rule(ModeLive, 0)
	broken.ID, broken.Undo = "broken", func(context.Context, string) error { return errFire }
	r, rec, _ := clocked(t, w, broken)
	a, _ := r.Apply(ctx, "broken", Candidate{Key: "a"})
	if _, err := r.Restore(ctx, a.ID, "user"); !errors.Is(err, errFire) {
		t.Fatalf("undo error: %v", err)
	}
	after := stored(t, r, a.ID)
	if after.Status != "acted" || !after.UndoAvailable || len(rec.Of(domain.EvRuleUndone)) != 0 {
		t.Errorf("after a failed restore: %+v", after)
	}
}

func stored(t *testing.T, r *Runner, id int64) store.RuleAction {
	t.Helper()
	a, ok, err := r.st.Action(ctx, id)
	if err != nil || !ok {
		t.Fatalf("action %d: %v %v", id, ok, err)
	}
	return a
}

func TestMarkPurged(t *testing.T) {
	w := &world{files: map[string]bool{"a": true}}
	r, _, _ := clocked(t, w)
	a, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	if err := r.MarkPurged(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, r, a.ID); got.Status != StatusPurged || got.UndoAvailable {
		t.Errorf("purged: %+v", got)
	}
	if err := r.MarkPurged(ctx, a.ID); err != nil {
		t.Errorf("purging twice: %v", err)
	}
	if got := stored(t, r, a.ID); got.Status != StatusPurged {
		t.Errorf("purged twice: %+v", got)
	}
	w.files["b"] = true
	b, _ := r.Apply(ctx, "purge", Candidate{Key: "b"})
	if _, err := r.Undo(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.MarkPurged(ctx, b.ID); !errors.Is(err, ErrNotActed) {
		t.Errorf("undone action purged: %v", err)
	}
	if got := stored(t, r, b.ID); got.Status != "undone" {
		t.Errorf("undone action changed: %+v", got)
	}
	if err := r.MarkPurged(ctx, 999); !errors.Is(err, ErrUnknownRule) {
		t.Errorf("unknown: %v", err)
	}
}
