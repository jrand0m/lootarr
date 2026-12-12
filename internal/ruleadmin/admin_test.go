// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"errors"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestSetModeStoresAndReloads(t *testing.T) {
	f := newFixture(t, "")
	v, err := f.admin.SetMode(ctx, "purge", "live", "user")
	if err != nil || v.Source != rules.SourceStored || v.Mode != rules.ModeLive || !v.Stored.Used || !v.Stored.SetAt.Equal(now) || f.reloads != 1 {
		t.Fatalf("%+v %v reloads %d", v, err, f.reloads)
	}
	if m, _ := f.runner.Mode("purge"); m != rules.ModeLive {
		t.Fatal("the next run uses the new mode")
	}
	if !strings.Contains(f.logs.String(), `msg="rule mode changed" rule=purge from=dry-run to=live source=stored actor=user`) {
		t.Fatal(f.logs.String())
	}
	again, err := f.admin.SetMode(ctx, "purge", "live", "user")
	if err != nil || again.Mode != rules.ModeLive {
		t.Fatal("setting the same mode twice is fine", err)
	}
}

func TestSetModeRefusals(t *testing.T) {
	f := newFixture(t, "automation:\n  rules:\n    dead:\n      mode: live\n")
	if _, err := f.admin.SetMode(ctx, "purge", "sometimes", "user"); !errors.Is(err, ErrInvalidMode) {
		t.Fatal(err)
	}
	if _, err := f.admin.SetMode(ctx, "ghost", "live", "user"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	_, err := f.admin.SetMode(ctx, "dead", "off", "user")
	if !errors.Is(err, ErrManaged) || err.Error() != "The config sets this rule's mode at automation.rules.dead.mode; change it there." {
		t.Fatal(err)
	}
	if list, _ := f.st.ModeOverrides().List(ctx); len(list) != 0 || f.reloads != 0 {
		t.Fatalf("nothing stored: %+v", list)
	}
}

func TestClearModeGoesBackToTheDefault(t *testing.T) {
	f := newFixture(t, "")
	_, _ = f.admin.SetMode(ctx, "purge", "live", "user")
	v, err := f.admin.ClearMode(ctx, "purge", "user")
	if err != nil || v.Source != rules.SourceDefault || v.Mode != rules.ModeDryRun || v.Stored != nil || f.reloads != 2 {
		t.Fatalf("%+v %v", v, err)
	}
	if !strings.Contains(f.logs.String(), `msg="rule mode changed" rule=purge from=live to=dry-run source=default actor=user`) {
		t.Fatal(f.logs.String())
	}
	if v, err := f.admin.ClearMode(ctx, "purge", "user"); err != nil || v.Source != rules.SourceDefault {
		t.Fatal("clearing twice is fine", err)
	}
	_ = f.st.ModeOverrides().Set(ctx, store.ModeOverride{Scope: store.ScopeRule, Name: "*", Mode: "off", SetAt: now})
	if v, err := f.admin.ClearMode(ctx, "purge", "user"); err != nil || v.Source != rules.SourceStoredAll || v.Mode != rules.ModeOff {
		t.Fatalf("a migration's choice stays: %+v %v", v, err)
	}
	if _, err := f.admin.ClearMode(ctx, "ghost", "user"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestClearModeRefusedWhenTheConfigSetsIt(t *testing.T) {
	f := newFixture(t, "")
	_, _ = f.admin.SetMode(ctx, "dead", "off", "user")
	f.setConfig("automation:\n  rules:\n    dead:\n      mode: live\n")
	if _, err := f.admin.ClearMode(ctx, "dead", "user"); !errors.Is(err, ErrManaged) {
		t.Fatal(err)
	}
	if list, _ := f.st.ModeOverrides().List(ctx); len(list) != 1 {
		t.Fatal("the stored row is kept")
	}
}

func TestRunNow(t *testing.T) {
	f := newFixture(t, "")
	job, err := f.admin.RunNow("purge", "user")
	if err != nil || job != "jobs.purge" || len(f.jobs.ran) != 1 || f.jobs.ran[0] != "jobs.purge" {
		t.Fatal(job, err, f.jobs.ran)
	}
	if !strings.Contains(f.logs.String(), `msg="rule run requested" rule=purge job=jobs.purge actor=user`) {
		t.Fatal(f.logs.String())
	}
	cases := map[string]error{"replace": ErrOnEvents, "dead": ErrJobPaused, "ghost": ErrNotFound}
	for id, want := range cases {
		if _, err := f.admin.RunNow(id, "user"); !errors.Is(err, want) {
			t.Errorf("%s: %v", id, err)
		}
	}
	_, _ = f.admin.SetMode(ctx, "purge", "off", "user")
	if _, err := f.admin.RunNow("purge", "user"); !errors.Is(err, ErrRuleOff) || err.Error() != "This rule is off; set it to dry-run or live to run it." {
		t.Fatal(err)
	}
	if len(f.jobs.ran) != 1 {
		t.Fatal("refusals run nothing")
	}
	_, _ = f.admin.SetMode(ctx, "purge", "dry-run", "user")
	f.jobs.err = errBroken
	if _, err := f.admin.RunNow("purge", "user"); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
}
