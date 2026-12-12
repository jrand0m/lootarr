// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"context"
	"sort"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// RuleView is a rule as the screen shows it.
type RuleView struct {
	rules.RuleInfo
	Source   rules.ModeSource `json:"source"`
	Managed  *config.Managed  `json:"managed,omitempty"` // when the config sets the mode
	Stored   *Stored          `json:"stored,omitempty"`  // the mode chosen here, if any
	Schedule *Schedule        `json:"schedule,omitempty"`
	RunNow   RunNow           `json:"runNow"`
	LastRun  *rules.RunView   `json:"lastRun,omitempty"`
	Acted24h int              `json:"acted24h"`
}

// Stored is a mode chosen here; Used is false while the config wins.
type Stored struct {
	Mode  string    `json:"mode"`
	SetAt time.Time `json:"setAt"`
	Used  bool      `json:"used"`
}

// Schedule is the job that runs a rule.
type Schedule struct {
	Job             string     `json:"job"`
	IntervalSeconds int64      `json:"intervalSeconds"`
	Enabled         bool       `json:"enabled"`
	NextRun         *time.Time `json:"nextRun,omitempty"`
	Running         bool       `json:"running"`
}

// RunNow says whether a person can run the rule now, and why not.
type RunNow struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// ModeKey is the config key that sets a rule's mode.
func ModeKey(id string) string { return "automation.rules." + id + ".mode" }

// state is everything the views are built from, read once.
type state struct {
	cfg   *config.Config
	ov    map[string]store.ModeOverride // by "scope:name"
	jobs  map[string]domain.JobState
	last  map[string]rules.RunView
	acted map[string]int
}

func (a *Admin) read(ctx context.Context) (state, error) {
	s := state{cfg: a.d.Config(), ov: map[string]store.ModeOverride{}, jobs: jobStates(a.d.Jobs)}
	list, err := a.d.Overrides.List(ctx)
	if err != nil {
		return s, err
	}
	for _, o := range list {
		s.ov[o.Scope+":"+o.Name] = o
	}
	if s.last, err = a.d.Runner.LastRuns(ctx); err != nil {
		return s, err
	}
	s.acted, err = a.d.Runner.ActedSince(ctx, a.d.Now().Add(-24*time.Hour))
	return s, err
}

// List returns every rule sorted by description and the number of actions
// they took in the last 24 hours.
func (a *Admin) List(ctx context.Context) ([]RuleView, int, error) {
	s, err := a.read(ctx)
	if err != nil {
		return nil, 0, err
	}
	infos := a.d.Runner.Rules()
	out := make([]RuleView, len(infos))
	total := 0
	for i, info := range infos {
		out[i] = viewOf(info, s, a.d.Schedules[info.ID])
		total += out[i].Acted24h
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Description < out[j].Description })
	return out, total, nil
}

// view is one rule's view.
func (a *Admin) view(ctx context.Context, info rules.RuleInfo) (RuleView, error) {
	s, err := a.read(ctx)
	return viewOf(info, s, a.d.Schedules[info.ID]), err
}

// viewOf builds a rule's view (pure); job is the job that runs it, if any.
func viewOf(info rules.RuleInfo, s state, job string) RuleView {
	modes := map[string]string{}
	for k, o := range s.ov {
		modes[k] = o.Mode
	}
	v := RuleView{RuleInfo: info, Source: rules.SourceOf(info.ID, s.cfg.RuleModes, modes), Acted24h: s.acted[info.ID]}
	if v.Source == rules.SourceConfig {
		v.Managed = s.cfg.ManagedBy(ModeKey(info.ID))
	}
	if o, ok := s.ov[store.ScopeRule+":"+info.ID]; ok {
		v.Stored = &Stored{Mode: o.Mode, SetAt: o.SetAt, Used: v.Source == rules.SourceStored}
	}
	if run, ok := s.last[info.ID]; ok {
		v.LastRun = &run
	}
	js, scheduled := s.jobs[job]
	if scheduled {
		v.Schedule = &Schedule{Job: job, IntervalSeconds: int64(js.Interval / time.Second), Enabled: js.Enabled, NextRun: js.NextRun,
			Running: js.Running}
	}
	if refused := runRefusal(info, v.Schedule); refused != nil {
		v.RunNow.Reason = refused.Message
	} else {
		v.RunNow.Available = true
	}
	return v
}

// runRefusal is why a person cannot run the rule now, or nil (pure).
func runRefusal(info rules.RuleInfo, sch *Schedule) *Refusal {
	switch {
	case sch == nil && info.Trigger != "":
		return refuse(ErrOnEvents, "This rule runs "+info.Trigger+"; it has nothing to run on its own.")
	case sch == nil:
		return refuse(ErrOnEvents, "This rule has nothing to run on its own.")
	case info.Mode == rules.ModeOff:
		return refuse(ErrRuleOff, "This rule is off; set it to dry-run or live to run it.")
	case !sch.Enabled:
		return refuse(ErrJobPaused, "Its job "+sch.Job+" is paused in System › Tasks.")
	}
	return nil
}

// RunDetail is one run with its rule (absent when the rule is gone).
type RunDetail struct {
	rules.RunView
	Rule *RuleView `json:"rule,omitempty"`
}

// Runs pages a rule's runs newest first.
func (a *Admin) Runs(ctx context.Context, ruleID string, cursor int64, limit int) ([]rules.RunView, int64, error) {
	return a.d.Runner.Runs(ctx, ruleID, cursor, limit)
}

// Run returns one run with its rule.
func (a *Admin) Run(ctx context.Context, id int64) (RunDetail, bool, error) {
	run, ok, err := a.d.Runner.FindRun(ctx, id)
	if err != nil || !ok {
		return RunDetail{}, ok, err
	}
	d := RunDetail{RunView: run}
	if info, known := a.d.Runner.Info(run.RuleID); known {
		v, err := a.view(ctx, info)
		if err != nil {
			return d, true, err
		}
		d.Rule = &v
	}
	return d, true, nil
}

func jobStates(j Jobs) map[string]domain.JobState {
	out := map[string]domain.JobState{}
	for _, s := range j.List() {
		out[s.Name] = s
	}
	return out
}
