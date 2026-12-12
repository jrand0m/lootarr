// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"time"

	"github.com/jrand0m/lootarr/internal/store"
)

// Reasons an undo is refused or fails.
const (
	ReasonNotActed      = "not_acted"
	ReasonAlreadyUndone = "already_undone"
	ReasonNotReversible = "not_reversible"
	ReasonExpired       = "expired"
	ReasonRuleGone      = "rule_gone"
	ReasonUndoFailed    = "undo_failed"
)

// UndoError says why an action was not undone; Message is a sentence for
// people. Every reason but undo_failed is also ErrNoUndo.
type UndoError struct {
	Reason  string
	Message string
	cause   error
}

func (e *UndoError) Error() string { return e.Message }

// Unwrap is the rule's own error when its undo failed.
func (e *UndoError) Unwrap() error { return e.cause }

// Is matches ErrNoUndo for refusals.
func (e *UndoError) Is(target error) bool { return target == ErrNoUndo && e.Reason != ReasonUndoFailed }

// undoRefusal is why the action cannot be undone now, or nil when it can;
// known says whether its rule is registered.
func undoRefusal(a store.RuleAction, rule Rule, known bool, now time.Time) *UndoError {
	refuse := func(reason, msg string) *UndoError { return &UndoError{Reason: reason, Message: msg} }
	switch {
	case a.Status == "undone":
		return refuse(ReasonAlreadyUndone, "This action was already undone.")
	case a.Status != "acted" || a.ActedAt == nil:
		return refuse(ReasonNotActed, "This action did nothing to undo.")
	case !known:
		return refuse(ReasonRuleGone, "The rule that did this is no longer available.")
	case rule.Undo == nil || a.Undo == "":
		return refuse(ReasonNotReversible, "This rule's actions cannot be undone.")
	case now.After(undoUntil(a)):
		return refuse(ReasonExpired, "The 30-day undo window closed on "+undoUntil(a).Format("2 January 2006")+".")
	}
	return nil
}

// undoUntil is the end of an acted action's undo window.
func undoUntil(a store.RuleAction) time.Time { return a.ActedAt.Add(UndoWindow) }
