// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package ruleadmin

import (
	"context"

	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// Refusal is why a change was not made; Message is a sentence for people.
// errors.Is matches the sentinel of the same code.
type Refusal struct {
	Code    string
	Message string
}

func (r *Refusal) Error() string { return r.Message }

// Is matches a refusal of the same code.
func (r *Refusal) Is(target error) bool {
	t, ok := target.(*Refusal)
	return ok && t.Code == r.Code
}

// The admin's refusals.
var (
	ErrNotFound    = &Refusal{Code: "not_found", Message: "no such rule"}
	ErrInvalidMode = &Refusal{Code: "invalid", Message: "mode must be off, dry-run or live"}
	ErrManaged     = &Refusal{Code: "managed"}
	ErrRuleOff     = &Refusal{Code: "rule_off"}
	ErrOnEvents    = &Refusal{Code: "on_events"}
	ErrJobPaused   = &Refusal{Code: "job_paused"}
)

func refuse(kind *Refusal, msg string) *Refusal { return &Refusal{Code: kind.Code, Message: msg} }

func validMode(m string) bool {
	switch rules.Mode(m) {
	case rules.ModeOff, rules.ModeDryRun, rules.ModeLive:
		return true
	}
	return false
}

// changeable is the rule when a person may change its mode.
func (a *Admin) changeable(id string) (rules.RuleInfo, error) {
	info, ok := a.d.Runner.Info(id)
	if !ok {
		return info, ErrNotFound
	}
	if _, set := a.d.Config().RuleModes[id]; set {
		return info, refuse(ErrManaged, "The config sets this rule's mode at "+ModeKey(id)+"; change it there.")
	}
	return info, nil
}

// SetMode stores a mode chosen for one rule; it applies from the rule's next
// run. Refused when the config sets the rule's mode.
func (a *Admin) SetMode(ctx context.Context, id, mode, actor string) (RuleView, error) {
	return a.change(ctx, id, actor, func() error {
		if !validMode(mode) {
			return ErrInvalidMode
		}
		return a.d.Overrides.Set(ctx, store.ModeOverride{Scope: store.ScopeRule, Name: id, Mode: mode, SetAt: a.d.Now()})
	})
}

// ClearMode removes the mode chosen for one rule, so it falls back to a
// migration's choice for every rule or its default.
func (a *Admin) ClearMode(ctx context.Context, id, actor string) (RuleView, error) {
	return a.change(ctx, id, actor, func() error { return a.d.Overrides.Delete(ctx, store.ScopeRule, id) })
}

// change writes a stored mode, reloads the runner's modes and logs the change.
func (a *Admin) change(ctx context.Context, id, actor string, write func() error) (RuleView, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	before, err := a.changeable(id)
	if err != nil {
		return RuleView{}, err
	}
	if err := write(); err != nil {
		return RuleView{}, err
	}
	if err := a.d.Reload(ctx); err != nil {
		return RuleView{}, err
	}
	after, _ := a.d.Runner.Info(id)
	v, err := a.view(ctx, after)
	a.d.Log.Info("rule mode changed", "rule", id, "from", before.Mode, "to", after.Mode, "source", v.Source, "actor", actor)
	return v, err
}

// RunNow asks the scheduler to run the rule's job now and returns the job.
func (a *Admin) RunNow(id, actor string) (string, error) {
	info, ok := a.d.Runner.Info(id)
	if !ok {
		return "", ErrNotFound
	}
	v := viewOf(info, state{cfg: a.d.Config(), jobs: jobStates(a.d.Jobs)}, a.d.Schedules[id])
	if refused := runRefusal(info, v.Schedule); refused != nil {
		return "", refused
	}
	if err := a.d.Jobs.RunNow(v.Schedule.Job); err != nil {
		return "", err
	}
	a.d.Log.Info("rule run requested", "rule", id, "job", v.Schedule.Job, "actor", actor)
	return v.Schedule.Job, nil
}
