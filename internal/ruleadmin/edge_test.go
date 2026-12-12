// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestRefusalsMatchOnlyTheirOwnKind(t *testing.T) {
	off := refuse(ErrRuleOff, "This rule is off.")
	if !errors.Is(off, ErrRuleOff) || errors.Is(off, ErrJobPaused) || errors.Is(off, errors.New("rule_off")) {
		t.Fatal("a refusal matches its own kind only")
	}
}

func TestRuleWithNothingToRun(t *testing.T) {
	r := runRefusal(rules.RuleInfo{ID: "x", Mode: rules.ModeLive}, nil)
	if r == nil || r.Code != ErrOnEvents.Code || r.Message != "This rule has nothing to run on its own." {
		t.Fatalf("%+v", r)
	}
	if r := runRefusal(rules.RuleInfo{ID: "x", Mode: rules.ModeLive, Trigger: "when a file lands"}, &Schedule{Job: "j", Enabled: true}); r != nil {
		t.Fatalf("a job rule runs now whatever else it says: %+v", r)
	}
}

func TestRulesWithTheSameDescriptionListByID(t *testing.T) {
	f := newFixture(t, "")
	for _, id := range []string{"zz", "aa"} {
		if err := f.runner.Register(rules.Rule{ID: id, Description: "Same words", Mode: rules.ModeOff, Act: noop}); err != nil {
			t.Fatal(err)
		}
	}
	views, _, err := f.admin.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range views {
		if v.Description == "Same words" {
			ids = append(ids, v.ID)
		}
	}
	if len(ids) != 2 || ids[0] != "aa" || ids[1] != "zz" {
		t.Fatal(ids)
	}
}

// brokenOverrides fails every read.
type brokenOverrides struct{ Overrides }

func (brokenOverrides) List(context.Context) ([]store.ModeOverride, error) {
	return nil, errors.New("disk gone")
}

func TestReadFailuresReachTheCaller(t *testing.T) {
	f := newFixture(t, "")
	id, err := f.st.Rules().StartRun(ctx, "purge", "dry-run", now)
	if err != nil {
		t.Fatal(err)
	}
	f.admin.d.Overrides = brokenOverrides{}
	if views, n, err := f.admin.List(ctx); err == nil || views != nil || n != 0 {
		t.Fatalf("list hid a read failure: %v %d %v", views, n, err)
	}
	if d, ok, err := f.admin.Run(ctx, id); err == nil || !ok || d.ID != id {
		t.Fatalf("run %+v %v %v", d, ok, err)
	}
}
