// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package ruleadmin lets people see and tune the automation rules: each
// rule's mode and where it comes from, its schedule, last run and recent
// actions; a mode chosen here (the config wins over it) and a run on demand
// through the scheduler.
package ruleadmin

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// Runner is the rule runner.
type Runner interface {
	Rules() []rules.RuleInfo
	Info(id string) (rules.RuleInfo, bool)
	LastRuns(ctx context.Context) (map[string]rules.RunView, error)
	ActedSince(ctx context.Context, t time.Time) (map[string]int, error)
	Runs(ctx context.Context, ruleID string, cursor int64, limit int) ([]rules.RunView, int64, error)
	FindRun(ctx context.Context, id int64) (rules.RunView, bool, error)
}

// Overrides stores modes chosen outside the config (store.ModeOverrides).
type Overrides interface {
	List(ctx context.Context) ([]store.ModeOverride, error)
	Set(ctx context.Context, o store.ModeOverride) error
	Delete(ctx context.Context, scope, name string) error
}

// Jobs is the scheduler.
type Jobs interface {
	List() []domain.JobState
	RunNow(name string) error
}

// Deps are what the admin works with.
type Deps struct {
	Runner    Runner
	Overrides Overrides
	Config    func() *config.Config
	Jobs      Jobs
	// Schedules maps the id of each rule that a job runs to the job's name.
	Schedules map[string]string
	// Reload re-reads the stored modes and hands the effective modes to the
	// runner.
	Reload func(ctx context.Context) error
	Now    func() time.Time
	Log    *slog.Logger
}

// Admin is the one writer of per-rule stored modes.
type Admin struct {
	d  Deps
	mu sync.Mutex // one mode change at a time
}

// New returns the admin; Now and Log may be nil.
func New(d Deps) *Admin {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Admin{d: d}
}
