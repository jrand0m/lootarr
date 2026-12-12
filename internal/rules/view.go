// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
)

// ActionFilter narrows a list of actions.
type ActionFilter = store.ActionFilter

// RuleInfo describes a registered rule.
type RuleInfo struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Default     Mode   `json:"defaultMode"`
	Mode        Mode   `json:"mode"`
	Cap         int    `json:"cap"`
	Reversible  bool   `json:"reversible"`
	Subject     string `json:"subject"`
	Trigger     string `json:"trigger,omitempty"`
}

// Rules lists the registered rules sorted by id, each with the mode its
// next run uses.
func (r *Runner) Rules() []RuleInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RuleInfo, 0, len(r.rules))
	for _, rule := range r.rules {
		out = append(out, r.infoOf(rule))
	}
	slices.SortFunc(out, func(a, b RuleInfo) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Info describes one registered rule.
func (r *Runner) Info(id string) (RuleInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rule, ok := r.rules[id]
	return r.infoOf(rule), ok
}

// infoOf describes a rule; r.mu is held.
func (r *Runner) infoOf(rule Rule) RuleInfo {
	mode, ok := r.modes[rule.ID]
	if !ok {
		mode = rule.Mode
	}
	return RuleInfo{ID: rule.ID, Description: rule.Description, Default: rule.Mode, Mode: mode, Cap: rule.Cap,
		Reversible: rule.Undo != nil, Subject: rule.Subject, Trigger: rule.Trigger}
}

// Links point from an action to what it touched.
type Links struct {
	Download int64  `json:"download,omitempty"`
	Item     string `json:"item,omitempty"` // item ref, e.g. movie:12
}

// ActionView is a stored action with what a person needs to judge it: undo
// availability recomputed now, its deadline, a reason sentence and links.
type ActionView struct {
	store.RuleAction
	UndoUntil *time.Time `json:"undoUntil,omitempty"`
	Reason    string     `json:"reason"`
	Links     Links      `json:"links"`
	RuleKnown bool       `json:"ruleKnown"`
}

// ActionViews pages the actions matching f newest first.
func (r *Runner) ActionViews(ctx context.Context, f ActionFilter, cursor int64, limit int) ([]ActionView, int64, error) {
	list, next, err := r.st.ActionsWhere(ctx, f, cursor, limit)
	out := make([]ActionView, len(list))
	for i, a := range list {
		out[i] = r.view(a)
	}
	return out, next, err
}

// view derives an action's view from its rule as registered now.
func (r *Runner) view(a store.RuleAction) ActionView {
	rule, err := r.rule(a.RuleID)
	v := ActionView{RuleAction: a, Reason: reasonOf(a, rule.Cap), Links: linksOf(rule.Subject, a.Candidate, a.Evidence),
		RuleKnown: err == nil}
	v.UndoAvailable = undoRefusal(a, rule, v.RuleKnown, r.now()) == nil
	if v.UndoAvailable {
		until := undoUntil(a)
		v.UndoUntil = &until
	}
	return v
}

// reasonOf is one sentence on what happened to a candidate (pure).
func reasonOf(a store.RuleAction, cap int) string {
	ops := strings.Join(a.Ops, ", ")
	switch a.Status {
	case "acted":
		return "Did: " + ops
	case "would-act":
		return "Would do: " + ops
	case "deferred":
		if cap > 0 {
			return "Left for the next run: this run's cap of " + strconv.Itoa(cap) + " was reached"
		}
		return "Left for the next run: this run's cap was reached"
	case "aborted":
		return "Left alone: " + cmp.Or(leftAloneWords[a.Error], a.Error)
	case "failed":
		return "Failed: " + a.Error
	case "undone":
		return "Undone on " + a.UndoneAt.UTC().Format("2 January 2006 at 15:04 UTC")
	}
	return "Acting now: " + ops
}

// leftAloneWords says in words why a candidate was left alone; other reasons read as recorded.
var leftAloneWords = map[string]string{"state changed": "the state changed before acting"}

// linksOf finds the download and item an action is about (pure): the key of
// a download rule, else the evidence's download and item.
func linksOf(subject, key string, evidence map[string]any) Links {
	var l Links
	if subject == "download" {
		l.Download, _ = strconv.ParseInt(key, 10, 64)
	} else {
		l.Download = number(evidence["download"])
	}
	l.Item, _ = evidence["item"].(string)
	return l
}

// number reads an integer from evidence kept in memory or decoded from JSON.
func number(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	}
	return 0
}

// Run statuses.
const (
	RunFinished    = "finished"
	RunRunning     = "running"
	RunInterrupted = "interrupted" // never finished and not running: stopped or crashed
)

// RunView is a stored run with its status.
type RunView struct {
	store.RuleRun
	Status string `json:"status"`
}

func (r *Runner) runView(run store.RuleRun) RunView {
	status := RunFinished
	if run.FinishedAt == nil {
		status = RunInterrupted
		if r.Running(run.RuleID) {
			status = RunRunning
		}
	}
	return RunView{RuleRun: run, Status: status}
}

// Runs pages a rule's runs newest first.
func (r *Runner) Runs(ctx context.Context, ruleID string, cursor int64, limit int) ([]RunView, int64, error) {
	list, next, err := r.st.Runs(ctx, ruleID, cursor, limit)
	out := make([]RunView, len(list))
	for i, run := range list {
		out[i] = r.runView(run)
	}
	return out, next, err
}

// FindRun returns one run.
func (r *Runner) FindRun(ctx context.Context, id int64) (RunView, bool, error) {
	run, ok, err := r.st.Run(ctx, id)
	return r.runView(run), ok, err
}

// LastRuns returns the newest run of every rule that ran.
func (r *Runner) LastRuns(ctx context.Context) (map[string]RunView, error) {
	runs, err := r.st.LastRuns(ctx)
	out := make(map[string]RunView, len(runs))
	for id, run := range runs {
		out[id] = r.runView(run)
	}
	return out, err
}

// ActedSince counts the acted actions per rule created at or after t.
func (r *Runner) ActedSince(ctx context.Context, t time.Time) (map[string]int, error) {
	return r.st.ActedSince(ctx, t)
}
