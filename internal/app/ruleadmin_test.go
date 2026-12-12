// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/overlimits"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/ruleadmin"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestEveryRuleIsListedWithItsScheduleOrTrigger(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	code, body := testkit.Do(t, f.srv, "GET", "/api/v1/rules", "")
	var got struct {
		Items []ruleadmin.RuleView `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &got); code != http.StatusOK || err != nil {
		t.Fatal(code, body)
	}
	jobs := map[string]string{importer.RuleRecyclePurge: PurgeJob, rotator.RuleDeadRelease: rotator.DeadJob, overlimits.RuleID: OverLimitsJob}
	if len(got.Items) != len(f.a.Rules.IDs()) {
		t.Fatalf("%d rules listed, %d registered", len(got.Items), len(f.a.Rules.IDs()))
	}
	for _, v := range got.Items {
		if m, _ := f.a.Rules.Mode(v.ID); v.Mode != m {
			t.Errorf("%s shows %s, runs %s", v.ID, v.Mode, m)
		}
		if job := jobs[v.ID]; job != "" && (v.Schedule == nil || v.Schedule.Job != job || !v.RunNow.Available) {
			t.Errorf("%s: %+v", v.ID, v.Schedule)
		}
		if jobs[v.ID] == "" && (v.Schedule != nil || v.Trigger == "") {
			t.Errorf("event rule %s: %+v", v.ID, v)
		}
	}
}

// appOn builds the app on st, as a restart would.
func appOn(t *testing.T, st *store.Store, cfg *config.Config) *App {
	t.Helper()
	bus := events.New()
	t.Cleanup(bus.Close)
	a, err := New(context.Background(), Deps{Config: func() *config.Config { return cfg }, Store: st, Bus: bus, Health: health.New(bus, nil, nil),
		Jobs: scheduler.New(scheduler.Options{}), HTTP: httpFor{}, Plugins: registry(), UIClients: func() int { return 0 },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func viewOf(t *testing.T, a *App, id string) ruleadmin.RuleView {
	t.Helper()
	views, _, err := a.RuleAdmin.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no rule %s", id)
	return ruleadmin.RuleView{}
}

func TestAStoredModeSurvivesARestartAndYieldsToTheConfig(t *testing.T) {
	ctx := context.Background()
	st := testkit.Store(t)
	cfg := testConfig(t.TempDir())
	a := appOn(t, st, cfg)
	if _, err := a.RuleAdmin.SetMode(ctx, importer.RuleRecyclePurge, "live", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Rules.Run(ctx, importer.RuleRecyclePurge); err != nil {
		t.Fatal(err)
	}
	runs, _, _ := a.Rules.Runs(ctx, importer.RuleRecyclePurge, 0, 1)
	if len(runs) != 1 || runs[0].Mode != "live" {
		t.Fatalf("the next run uses the shown mode: %+v", runs)
	}
	restarted := appOn(t, st, cfg)
	if v := viewOf(t, restarted, importer.RuleRecyclePurge); v.Source != rules.SourceStored || v.Mode != rules.ModeLive {
		t.Fatalf("after a restart: %+v", v)
	}
	withKey := *cfg
	withKey.RuleModes = map[string]string{importer.RuleRecyclePurge: "off"}
	restarted.d.Config = func() *config.Config { return &withKey }
	restarted.OnConfig(&withKey)
	v := viewOf(t, restarted, importer.RuleRecyclePurge)
	if v.Source != rules.SourceConfig || v.Mode != rules.ModeOff || v.Stored == nil || v.Stored.Used {
		t.Fatalf("the config wins: %+v %+v", v, v.Stored)
	}
	restarted.d.Config = func() *config.Config { return cfg }
	restarted.OnConfig(cfg)
	if v := viewOf(t, restarted, importer.RuleRecyclePurge); v.Source != rules.SourceStored || v.Mode != rules.ModeLive {
		t.Fatalf("the key removed: %+v", v)
	}
}

func TestRuleModesAndSourceOfAgree(t *testing.T) {
	ids := []string{"a"}
	for mask := range 8 {
		cfg, ov := map[string]string{}, map[string]string{}
		if mask&1 != 0 {
			cfg["a"] = "live"
		}
		if mask&2 != 0 {
			ov["rule:a"] = "off"
		}
		if mask&4 != 0 {
			ov["rule:*"] = "dry-run"
		}
		mode, set := RuleModes(cfg, ov, ids)["a"]
		var want string
		switch rules.SourceOf("a", cfg, ov) {
		case rules.SourceConfig:
			want = cfg["a"]
		case rules.SourceStored:
			want = ov["rule:a"]
		case rules.SourceStoredAll:
			want = ov["rule:*"]
		}
		if string(mode) != want || set != (want != "") {
			t.Errorf("mask %03b: runner gets %q, source says %q", mask, mode, want)
		}
	}
}
