// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type page struct {
	Items      []ActionView `json:"items"`
	NextCursor string       `json:"nextCursor"`
}

func TestActionFiltersOverHTTP(t *testing.T) {
	w := &world{files: map[string]bool{"a": true, "b": true, "c": true}}
	r, _ := newRunner(t, w.rule(ModeLive, 2))
	if _, err := r.Run(ctx, "purge"); err != nil {
		t.Fatal(err)
	}
	srv := testkit.Serve(t, func(m testkit.Mux) { r.Mount(m) })
	get := func(q string) (int, page, string) {
		code, body := testkit.Do(t, srv, "GET", "/api/v1/rules/actions"+q, "")
		var p page
		_ = json.Unmarshal([]byte(body), &p)
		return code, p, body
	}
	since := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for q, want := range map[string]int{"": 3, "?rule=purge": 3, "?rule=other": 0, "?classification=acted": 2,
		"?classification=deferred&status=deferred": 1, "?status=acted": 2, "?run=1": 3, "?run=2": 0, "?since=" + since: 3,
		"?since=2999-01-01T00:00:00Z": 0} {
		if code, p, body := get(q); code != 200 || len(p.Items) != want {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
	_, p, _ := get("?classification=acted&limit=1")
	if p.NextCursor == "" || p.Items[0].Reason != "Did: delete c" && p.Items[0].Reason != "Did: delete b" || !p.Items[0].UndoAvailable ||
		p.Items[0].UndoUntil == nil || !p.Items[0].RuleKnown {
		t.Fatalf("%+v", p)
	}
	for q, field := range map[string]string{"?classification=nope": "classification", "?status=gone": "status", "?run=0": "run",
		"?run=x": "run", "?since=yesterday": "since"} {
		code, body := testkit.Do(t, srv, "GET", "/api/v1/rules/actions"+q, "")
		if code != 400 || !strings.Contains(body, `"field":"`+field+`"`) || !strings.Contains(body, `"invalid"`) {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
}

func TestUndoOverHTTP(t *testing.T) {
	w := &world{files: map[string]bool{"a": true, "b": true}}
	rule := w.rule(ModeLive, 0)
	r, rec := newRunner(t, rule)
	a, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	srv := testkit.Serve(t, func(m testkit.Mux) { r.Mount(m) })
	code, body := testkit.Do(t, srv, "POST", "/api/v1/rules/actions/"+itoa(a.ID)+"/undo", "")
	var v ActionView
	_ = json.Unmarshal([]byte(body), &v)
	if code != 200 || v.Status != "undone" || v.UndoAvailable || !strings.HasPrefix(v.Reason, "Undone on ") {
		t.Fatal(code, body)
	}
	if ev := rec.Of(domain.EvRuleUndone); len(ev) != 1 || ev[0].Actor != "user" {
		t.Fatalf("history: %+v", ev)
	}
	code, body = testkit.Do(t, srv, "POST", "/api/v1/rules/actions/"+itoa(a.ID)+"/undo", "")
	if code != 409 || !strings.Contains(body, `"no_undo"`) || !strings.Contains(body, "This action was already undone.") {
		t.Fatal(code, body)
	}
}

func TestUndoFailureOverHTTP(t *testing.T) {
	w := &world{files: map[string]bool{"a": true}}
	rule := w.rule(ModeLive, 0)
	rule.Undo = func(context.Context, string) error { return errors.New("a file already exists at /m/a") }
	r, _ := newRunner(t, rule)
	a, _ := r.Apply(ctx, "purge", Candidate{Key: "a"})
	srv := testkit.Serve(t, func(m testkit.Mux) { r.Mount(m) })
	code, body := testkit.Do(t, srv, "POST", "/api/v1/rules/actions/"+itoa(a.ID)+"/undo", "")
	if code != 409 || !strings.Contains(body, `"undo_failed"`) || !strings.Contains(body, "a file already exists at /m/a") {
		t.Fatal(code, body)
	}
}
