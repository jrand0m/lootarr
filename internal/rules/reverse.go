// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"context"
	"errors"
	"fmt"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// StatusPurged closes an acted action whose result is gone for good: a
// recycled file deleted by the purge or by the owner. It cannot be undone.
const StatusPurged = "purged"

// ErrNotActed refuses to close an action that is not acted.
var ErrNotActed = errors.New("action is not acted")

// Restore reverses an acted action like Undo, with no time limit: the
// owner asks for it, and the rule's undo checks that its result still
// exists. rule.undone names the given actor.
func (r *Runner) Restore(ctx context.Context, actionID int64, actor string) (store.RuleAction, error) {
	a, rule, err := r.actionOf(ctx, actionID)
	if err != nil {
		return a, err
	}
	if !a.UndoAvailable || rule.Undo == nil {
		return a, ErrNoUndo
	}
	return r.reverse(ctx, rule, a, actor)
}

// MarkPurged closes an acted action as purged; closing it twice is fine.
func (r *Runner) MarkPurged(ctx context.Context, actionID int64) error {
	a, ok, err := r.st.Action(ctx, actionID)
	switch {
	case err != nil || !ok:
		return errors.Join(fmt.Errorf("%w: no action %d", ErrUnknownRule, actionID), err)
	case a.Status == StatusPurged:
		return nil
	case a.Status != ClassActed:
		return fmt.Errorf("%w: action %d is %s", ErrNotActed, actionID, a.Status)
	}
	return r.st.SetStatus(ctx, actionID, StatusPurged)
}

// actionOf loads an action and its rule.
func (r *Runner) actionOf(ctx context.Context, actionID int64) (store.RuleAction, Rule, error) {
	a, ok, err := r.st.Action(ctx, actionID)
	if err != nil || !ok {
		return a, Rule{}, errors.Join(fmt.Errorf("%w: no action %d", ErrUnknownRule, actionID), err)
	}
	rule, err := r.rule(a.RuleID)
	return a, rule, err
}

// reverse runs the rule's undo and records the action undone; the rule's own
// failure is an *UndoError.
func (r *Runner) reverse(ctx context.Context, rule Rule, a store.RuleAction, actor string) (store.RuleAction, error) {
	if err := rule.Undo(ctx, a.Undo); err != nil {
		return a, &UndoError{Reason: ReasonUndoFailed, Message: err.Error(), cause: err}
	}
	at := r.now()
	a.Status, a.UndoneAt, a.UndoAvailable = "undone", &at, false
	if err := r.st.FinishAction(ctx, a); err != nil {
		return a, err
	}
	r.publish(domain.EvRuleUndone, actor, domain.RuleEventData{RuleID: a.RuleID, Mode: a.Mode, ActionID: a.ID, RunID: a.RunID})
	r.log.Info("rule undone", "rule", a.RuleID, "action", a.ID, "actor", actor)
	return a, nil
}
