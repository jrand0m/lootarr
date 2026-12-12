// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestListDescribesEveryRule(t *testing.T) {
	f := newFixture(t, "automation:\n  rules:\n    dead:\n      mode: live\n")
	views, acted, err := f.admin.List(ctx)
	if err != nil || len(views) != 3 || acted != 0 {
		t.Fatalf("%+v %d %v", views, acted, err)
	}
	if views[0].ID != "purge" || views[1].ID != "dead" || views[2].ID != "replace" {
		t.Fatalf("sorted by description: %s %s %s", views[0].ID, views[1].ID, views[2].ID)
	}
	purge := views[0]
	if purge.Mode != rules.ModeDryRun || purge.Source != rules.SourceDefault || purge.Managed != nil || purge.Stored != nil ||
		purge.Cap != 5 || !purge.Reversible || purge.Subject != "file" || purge.LastRun != nil {
		t.Fatalf("purge %+v", purge)
	}
	if s := purge.Schedule; s == nil || s.Job != "jobs.purge" || s.IntervalSeconds != 86400 || !s.Enabled || s.Running ||
		s.NextRun == nil || !s.NextRun.Equal(now.Add(time.Hour)) {
		t.Fatalf("schedule %+v", purge.Schedule)
	}
	if !purge.RunNow.Available || purge.RunNow.Reason != "" {
		t.Fatalf("run now %+v", purge.RunNow)
	}
	dead := views[1]
	if dead.Mode != rules.ModeLive || dead.Source != rules.SourceConfig ||
		*dead.Managed != (config.Managed{Key: "automation.rules.dead.mode", Kind: config.SourceFile, File: "lootarr.yml"}) {
		t.Fatalf("dead %+v %+v", dead, dead.Managed)
	}
	if !dead.Schedule.Running || dead.Schedule.Enabled || dead.RunNow.Available || dead.RunNow.Reason != "Its job jobs.dead is paused in System › Tasks." {
		t.Fatalf("paused %+v %+v", dead.Schedule, dead.RunNow)
	}
	replace := views[2]
	if replace.Schedule != nil || replace.Trigger != "when an upgrade replaces a file" || replace.RunNow.Available ||
		replace.RunNow.Reason != "This rule runs when an upgrade replaces a file; it has nothing to run on its own." {
		t.Fatalf("replace %+v", replace)
	}
}

func TestListShowsStoredModesAndTheirUse(t *testing.T) {
	f := newFixture(t, "automation:\n  rules:\n    dead:\n      mode: live\n")
	set := now.Add(-time.Hour)
	for _, o := range []store.ModeOverride{{Scope: store.ScopeRule, Name: "dead", Mode: "off", SetAt: set},
		{Scope: store.ScopeRule, Name: "purge", Mode: "off", SetAt: set}, {Scope: store.ScopeRule, Name: "*", Mode: "live", SetAt: set},
		{Scope: store.ScopeKind, Name: "movie", Mode: "shadow", SetAt: set}} {
		_ = f.st.ModeOverrides().Set(ctx, o)
	}
	_ = f.reload(ctx)
	dead := f.view("dead")
	if dead.Source != rules.SourceConfig || dead.Stored == nil || dead.Stored.Used || dead.Stored.Mode != "off" || dead.Mode != rules.ModeLive {
		t.Fatalf("config wins over the stored row: %+v %+v", dead, dead.Stored)
	}
	purge := f.view("purge")
	if purge.Source != rules.SourceStored || !purge.Stored.Used || !purge.Stored.SetAt.Equal(set) || purge.Mode != rules.ModeOff {
		t.Fatalf("stored %+v %+v", purge, purge.Stored)
	}
	if purge.RunNow.Available || purge.RunNow.Reason != "This rule is off; set it to dry-run or live to run it." {
		t.Fatalf("off %+v", purge.RunNow)
	}
	replace := f.view("replace")
	if replace.Source != rules.SourceStoredAll || replace.Stored != nil || replace.Mode != rules.ModeLive {
		t.Fatalf("set by migration %+v", replace)
	}
}

func TestListCountsActionsOfTheLastDay(t *testing.T) {
	f := newFixture(t, "")
	r := f.st.Rules()
	run, _ := r.StartRun(ctx, "purge", "live", now.Add(-2*time.Hour))
	_ = r.FinishRun(ctx, run, map[string]int{"acted": 2}, now.Add(-2*time.Hour))
	for _, at := range []time.Duration{-25 * time.Hour, -24 * time.Hour, -time.Hour} {
		_, _ = r.AddAction(ctx, store.RuleAction{RunID: run, RuleID: "purge", Mode: "live", Candidate: "k", Classification: "acted",
			Status: "acted", CreatedAt: now.Add(at)})
	}
	_, _ = r.AddAction(ctx, store.RuleAction{RunID: run, RuleID: "dead", Mode: "live", Candidate: "k", Classification: "acted",
		Status: "undone", CreatedAt: now.Add(-time.Minute)})
	_, _ = r.AddAction(ctx, store.RuleAction{RunID: run, RuleID: "dead", Mode: "live", Candidate: "k", Classification: "would-act",
		Status: "would-act", CreatedAt: now.Add(-time.Minute)})
	views, acted, err := f.admin.List(ctx)
	if err != nil || acted != 3 {
		t.Fatalf("%d %v", acted, err)
	}
	purge := f.view("purge")
	if purge.Acted24h != 2 || purge.LastRun == nil || purge.LastRun.ID != run || purge.LastRun.Status != rules.RunFinished {
		t.Fatalf("%+v %+v", purge, purge.LastRun)
	}
	if f.view("dead").Acted24h != 1 || len(views) != 3 {
		t.Fatal("undone actions acted too")
	}
}
