// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
)

// Mount registers GET /api/v1/rules/actions and POST /api/v1/rules/actions/{id}/undo.
func (r *Runner) Mount(m api.Mounter) {
	m.Handle("GET /api/v1/rules/actions", r.listActions)
	m.Handle("POST /api/v1/rules/actions/{id}/undo", r.undo)
}

var (
	classifications = []string{ClassActed, ClassWouldAct, ClassDeferred, ClassAmbig}
	statuses        = []string{"planned", "acted", "failed", "undone", "would-act", "deferred", "aborted"}
)

// parseFilter reads the action filters of a query; field names the bad one.
func parseFilter(q url.Values) (f ActionFilter, field string) {
	f.Rule, f.Classification, f.Status = q.Get("rule"), q.Get("classification"), q.Get("status")
	var runErr, sinceErr error
	f.Run, runErr = optional(q.Get("run"), positive)
	f.Since, sinceErr = optional(q.Get("since"), func(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) })
	switch {
	case !oneOf(f.Classification, classifications):
		return f, "classification"
	case !oneOf(f.Status, statuses):
		return f, "status"
	case runErr != nil:
		return f, "run"
	case sinceErr != nil:
		return f, "since"
	}
	return f, ""
}

// oneOf accepts an unset value or one of the allowed ones.
func oneOf(v string, allowed []string) bool { return v == "" || slices.Contains(allowed, v) }

// optional parses s when set; unset is the zero value.
func optional[T any](s string, parse func(string) (T, error)) (T, error) {
	var zero T
	if s == "" {
		return zero, nil
	}
	return parse(s)
}

var errNotPositive = errors.New("must be a whole number above 0")

func positive(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err == nil && n <= 0 {
		err = errNotPositive
	}
	return n, err
}

func (r *Runner) listActions(w http.ResponseWriter, req *http.Request) {
	cursor, limit, ok := api.Page(w, req)
	if !ok {
		return
	}
	f, bad := parseFilter(req.URL.Query())
	if bad != "" {
		api.WriteError(w, http.StatusBadRequest, "invalid", bad+" has an unknown value", bad)
		return
	}
	items, next, err := r.ActionViews(req.Context(), f, cursor, limit)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
		return
	}
	api.WritePage(w, items, next)
}

func (r *Runner) undo(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid", "action id must be a number", "id")
		return
	}
	a, err := r.UndoBy(req.Context(), id, "user")
	var refused *UndoError
	switch {
	case errors.Is(err, ErrUnknownRule):
		api.WriteError(w, http.StatusNotFound, "not_found", err.Error(), "id")
	case errors.As(err, &refused):
		api.WriteError(w, http.StatusConflict, undoCode(refused), refused.Message, "")
	case err != nil:
		api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
	default:
		api.WriteJSON(w, http.StatusOK, r.view(a))
	}
}

// undoCode is the API error code of a refusal: the rule's own failure is
// undo_failed, every other reason no_undo.
func undoCode(e *UndoError) string {
	if e.Reason == ReasonUndoFailed {
		return ReasonUndoFailed
	}
	return "no_undo"
}
