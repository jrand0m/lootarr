// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var ctx = context.Background()

var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

// fakeJobs is the scheduler.
type fakeJobs struct {
	states []domain.JobState
	ran    []string
	err    error
}

func (j *fakeJobs) List() []domain.JobState { return j.states }
func (j *fakeJobs) RunNow(name string) error {
	j.ran = append(j.ran, name)
	return j.err
}

type fixture struct {
	t       *testing.T
	st      *store.Store
	runner  *rules.Runner
	cfg     *config.Config
	jobs    *fakeJobs
	reloads int
	logs    bytes.Buffer
	admin   *Admin
}

func noop(context.Context, rules.Candidate) (string, error) { return "", nil }

// newFixture registers a job rule "purge" (dry-run, cap 5, reversible), a
// job rule "dead" (dry-run) and an event rule "replace" (live).
func newFixture(t *testing.T, yml string) *fixture {
	t.Helper()
	f := &fixture{t: t, st: testkit.Store(t), jobs: &fakeJobs{}}
	f.runner = rules.New(f.st.Rules(), nil, func() time.Time { return now })
	for _, r := range []rules.Rule{
		{ID: "purge", Description: "Deletes old files", Mode: rules.ModeDryRun, Cap: 5, Act: noop,
			Undo: func(context.Context, string) error { return nil }, Subject: "file"},
		{ID: "dead", Description: "Gives up dead torrents", Mode: rules.ModeDryRun, Act: noop, Subject: "download"},
		{ID: "replace", Description: "Moves replaced files", Mode: rules.ModeLive, Act: noop, Trigger: "when an upgrade replaces a file"},
	} {
		if err := f.runner.Register(r); err != nil {
			t.Fatal(err)
		}
	}
	f.jobs.states = []domain.JobState{
		{Name: "jobs.purge", Enabled: true, Interval: 24 * time.Hour, NextRun: ptr(now.Add(time.Hour))},
		{Name: "jobs.dead", Enabled: false, Interval: time.Hour, Running: true},
	}
	f.setConfig(yml)
	f.admin = New(Deps{Runner: f.runner, Overrides: f.st.ModeOverrides(), Config: func() *config.Config { return f.cfg }, Jobs: f.jobs,
		Schedules: map[string]string{"purge": "jobs.purge", "dead": "jobs.dead"}, Reload: f.reload,
		Now: func() time.Time { return now }, Log: slog.New(slog.NewTextHandler(&f.logs, nil))})
	return f
}

func ptr[T any](v T) *T { return &v }

func (f *fixture) setConfig(yml string) {
	f.t.Helper()
	cfg, err := config.LoadFrom(config.Source{Kind: config.SourceFile, Path: "lootarr.yml"},
		config.Inputs{ReadFile: func(string) ([]byte, error) { return []byte(yml), nil }}, plugin.NewRegistry())
	if err != nil {
		f.t.Fatal(err)
	}
	f.cfg = f.applied(cfg)
}

// applied hands the modes to the runner the way the app does on a reload.
func (f *fixture) applied(cfg *config.Config) *config.Config {
	list, _ := f.st.ModeOverrides().List(ctx)
	modes := map[string]rules.Mode{}
	for _, id := range f.runner.IDs() {
		for _, o := range list {
			if o.Scope == store.ScopeRule && (o.Name == id || o.Name == "*" && modes[id] == "") {
				modes[id] = rules.Mode(o.Mode)
			}
		}
		if m, ok := cfg.RuleModes[id]; ok {
			modes[id] = rules.Mode(m)
		}
	}
	f.runner.SetModes(modes)
	return cfg
}

func (f *fixture) reload(context.Context) error {
	f.reloads++
	f.applied(f.cfg)
	return nil
}

func (f *fixture) view(id string) RuleView {
	f.t.Helper()
	views, _, err := f.admin.List(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, v := range views {
		if v.ID == id {
			return v
		}
	}
	f.t.Fatalf("no rule %s", id)
	return RuleView{}
}

var errBroken = errors.New("broken")
