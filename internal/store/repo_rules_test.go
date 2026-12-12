// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

// seedRules writes two runs of "a" and one unfinished run of "b" with actions.
func seedRules(t *testing.T, r Rules) (runA1, runA2, runB int64) {
	t.Helper()
	ctx := context.Background()
	runA1, _ = r.StartRun(ctx, "a", "dry-run", t0)
	_ = r.FinishRun(ctx, runA1, map[string]int{"would-act": 1}, t0.Add(time.Second))
	runA2, _ = r.StartRun(ctx, "a", "live", t0.Add(time.Hour))
	_ = r.FinishRun(ctx, runA2, map[string]int{"acted": 2, "deferred": 1}, t0.Add(time.Hour+time.Second))
	runB, _ = r.StartRun(ctx, "b", "live", t0.Add(2*time.Hour))
	add := func(run int64, rule, class, status string, at time.Time) {
		if _, err := r.AddAction(ctx, RuleAction{RunID: run, RuleID: rule, Mode: "live", Candidate: "k", Classification: class,
			Status: status, CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	add(runA1, "a", "would-act", "would-act", t0)                 // 1
	add(runA2, "a", "acted", "acted", t0.Add(time.Hour))          // 2
	add(runA2, "a", "acted", "undone", t0.Add(time.Hour))         // 3
	add(runA2, "a", "deferred", "deferred", t0.Add(time.Hour))    // 4
	add(runB, "b", "acted", "acted", t0.Add(2*time.Hour))         // 5
	add(runB, "b", "ambiguous", "aborted", t0.Add(2*time.Hour))   // 6
	add(runB, "b", "would-act", "would-act", t0.Add(3*time.Hour)) // 7
	return runA1, runA2, runB
}

func ids(list []RuleAction) []int64 {
	out := make([]int64, len(list))
	for i, a := range list {
		out[i] = a.ID
	}
	return out
}

func sameIDs(got []int64, want ...int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestActionsWhereFiltersAndPages(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Rules()
	runA1, runA2, runB := seedRules(t, r)
	cases := []struct {
		name string
		f    ActionFilter
		want []int64
	}{
		{"none", ActionFilter{}, []int64{7, 6, 5, 4, 3, 2, 1}},
		{"rule", ActionFilter{Rule: "a"}, []int64{4, 3, 2, 1}},
		{"classification", ActionFilter{Classification: "acted"}, []int64{5, 3, 2}},
		{"status", ActionFilter{Status: "acted"}, []int64{5, 2}},
		{"run", ActionFilter{Run: runA2}, []int64{4, 3, 2}},
		{"first run", ActionFilter{Run: runA1}, []int64{1}},
		{"since", ActionFilter{Since: t0.Add(2 * time.Hour)}, []int64{7, 6, 5}},
		{"rule and classification", ActionFilter{Rule: "a", Classification: "acted"}, []int64{3, 2}},
		{"run and status", ActionFilter{Run: runB, Status: "aborted"}, []int64{6}},
		{"since and rule", ActionFilter{Since: t0.Add(time.Hour), Rule: "b"}, []int64{7, 6, 5}},
		{"unknown rule", ActionFilter{Rule: "zzz"}, nil},
	}
	for _, c := range cases {
		got, next, err := r.ActionsWhere(ctx, c.f, 0, 50)
		if err != nil || !sameIDs(ids(got), c.want...) || next != 0 {
			t.Errorf("%s: %v next %d %v", c.name, ids(got), next, err)
		}
	}
	page, next, _ := r.ActionsWhere(ctx, ActionFilter{Rule: "a"}, 0, 2)
	if !sameIDs(ids(page), 4, 3) || next != 3 {
		t.Fatalf("first page %v next %d", ids(page), next)
	}
	page, next, _ = r.ActionsWhere(ctx, ActionFilter{Rule: "a"}, next, 2)
	if !sameIDs(ids(page), 2, 1) || next != 1 {
		t.Fatalf("second page %v next %d", ids(page), next)
	}
	page, next, _ = r.ActionsWhere(ctx, ActionFilter{Rule: "a"}, next, 2)
	if len(page) != 0 || next != 0 {
		t.Fatalf("last page %v next %d", ids(page), next)
	}
	if page, next, err := r.ActionsWhere(ctx, ActionFilter{}, 0, 0); err != nil || len(page) != 0 || next != 0 {
		t.Fatalf("empty page %v next %d %v", ids(page), next, err)
	}
	all, n1, _ := r.Actions(ctx, 6, 3)
	where, n2, _ := r.ActionsWhere(ctx, ActionFilter{}, 6, 3)
	if !sameIDs(ids(all), ids(where)...) || n1 != n2 || !sameIDs(ids(all), 5, 4, 3) {
		t.Fatalf("Actions %v %d, ActionsWhere %v %d", ids(all), n1, ids(where), n2)
	}
}

func TestRunsRunAndLastRuns(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Rules()
	runA1, runA2, runB := seedRules(t, r)
	runs, next, err := r.Runs(ctx, "a", 0, 1)
	if err != nil || len(runs) != 1 || runs[0].ID != runA2 || next != runA2 {
		t.Fatalf("%+v %d %v", runs, next, err)
	}
	runs, next, _ = r.Runs(ctx, "a", next, 1)
	if len(runs) != 1 || runs[0].ID != runA1 || next != runA1 {
		t.Fatalf("%+v %d", runs, next)
	}
	if runs, next, _ = r.Runs(ctx, "a", next, 1); len(runs) != 0 || next != 0 {
		t.Fatalf("%+v %d", runs, next)
	}
	run, ok, err := r.Run(ctx, runA2)
	if err != nil || !ok || run.RuleID != "a" || run.Mode != "live" || !run.StartedAt.Equal(t0.Add(time.Hour)) ||
		run.FinishedAt == nil || !run.FinishedAt.Equal(t0.Add(time.Hour+time.Second)) || run.Counts["acted"] != 2 || run.Counts["deferred"] != 1 {
		t.Fatalf("%+v %v %v", run, ok, err)
	}
	if run, ok, _ := r.Run(ctx, runB); !ok || run.FinishedAt != nil || len(run.Counts) != 0 {
		t.Fatalf("unfinished %+v", run)
	}
	if _, ok, err := r.Run(ctx, 999); ok || err != nil {
		t.Fatal(ok, err)
	}
	last, err := r.LastRuns(ctx)
	if err != nil || len(last) != 2 || last["a"].ID != runA2 || last["b"].ID != runB || last["a"].Counts["acted"] != 2 {
		t.Fatalf("%+v %v", last, err)
	}
}

func TestActedSinceCountsActedPerRule(t *testing.T) {
	ctx := context.Background()
	r := open(t, t.TempDir()).Rules()
	seedRules(t, r)
	got, err := r.ActedSince(ctx, t0.Add(time.Hour))
	if err != nil || len(got) != 2 || got["a"] != 2 || got["b"] != 1 {
		t.Fatalf("%v %v", got, err)
	}
	if got, _ := r.ActedSince(ctx, t0.Add(2*time.Hour+time.Millisecond)); len(got) != 0 {
		t.Fatalf("after every action: %v", got)
	}
}

func TestRuleReadIndexesOnAnOlderDatabase(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	all, err := loadMigrations(migrationFS)
	if err != nil {
		t.Fatal(err)
	}
	var older []migration
	for _, m := range all {
		if m.version < 480 {
			older = append(older, m)
		}
	}
	db, err := openDB(filepath.Join(dir, DBFile), false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(ctx, db, older, "", filepath.Join(dir, "b"), Progress{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO rule_runs (rule_id, mode, started_at) VALUES ('a', 'live', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(ctx, db, all, "", filepath.Join(dir, "b"), Progress{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rule_runs_rule", "rule_actions_run", "rule_actions_created"} {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?", name).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s: %d %v", name, n, err)
		}
	}
	var runs int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM rule_runs").Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("data kept: %d %v", runs, err)
	}
	_ = db.Close()
}

func TestRulePagesReportAClosedDatabase(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Rules()
	seedRules(t, r)
	_ = s.Close()
	if got, next, err := r.ActionsWhere(ctx, ActionFilter{}, 0, 10); err == nil || got != nil || next != 0 {
		t.Fatalf("actions %v %d %v", got, next, err)
	}
	if got, next, err := r.Runs(ctx, "a", 0, 10); err == nil || got != nil || next != 0 {
		t.Fatalf("runs %v %d %v", got, next, err)
	}
}
