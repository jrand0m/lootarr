// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
)

type fakePriority struct {
	req      rescuer.ListRequest
	id       int64
	by       string
	answer   string
	level    string
	page     int
	search   string
	release  string
	confirm  bool
	ended    bool
	listing  rescuer.Listing
	view     rescuer.View
	answered rescuer.Answered
	releases rescuer.ReleasePage
	picked   rescuer.Picked
	err      error
}

func (f *fakePriority) List(_ context.Context, req rescuer.ListRequest) (rescuer.Listing, error) {
	f.req = req
	return f.listing, f.err
}

func (f *fakePriority) Prioritise(_ context.Context, id int64, by string) (rescuer.View, error) {
	f.id, f.by = id, by
	return f.view, f.err
}

func (f *fakePriority) Stop(_ context.Context, id int64, by string) (bool, error) {
	f.id, f.by = id, by
	return f.ended, f.err
}

func (f *fakePriority) Answer(_ context.Context, id int64, answer, level, by string) (rescuer.Answered, error) {
	f.id, f.answer, f.level, f.by = id, answer, level, by
	return f.answered, f.err
}

func (f *fakePriority) Releases(_ context.Context, id int64, page int, search string) (rescuer.ReleasePage, error) {
	f.id, f.page, f.search = id, page, search
	return f.releases, f.err
}

func (f *fakePriority) GrabRelease(_ context.Context, id int64, releaseID string, confirm bool, by string) (rescuer.Picked, error) {
	f.id, f.release, f.confirm, f.by = id, releaseID, confirm, by
	return f.picked, f.err
}

func TestPriorityTools(t *testing.T) {
	h := newHarness(t)
	view := rescuer.View{ID: 4, DownloadID: 9, Title: "Dune", Kind: domain.KindMovie, Step: "pinned"}
	h.pr.listing = rescuer.Listing{Priorities: []rescuer.View{view}, Max: 3}
	out := h.ok(t, "list_priorities", map[string]any{"downloadId": 9, "downloads": true, "query": "du", "page": 2}, "1 of 3 prioritised")
	if h.pr.req != (rescuer.ListRequest{DownloadID: 9, Downloads: true, Query: "du", Page: 2}) || out.Data["max"] != float64(3) {
		t.Fatalf("%+v %v", h.pr.req, out.Data)
	}
	h.pr.view = view
	out = h.ok(t, "prioritize_download", map[string]any{"id": 9}, "prioritised Dune")
	if h.pr.id != 9 || h.pr.by != "mcp:unknown" || out.Data["priority"] == nil {
		t.Fatalf("%+v %v", h.pr, out.Data)
	}
	h.ok(t, "stop_priority", map[string]any{"id": 4}, "nothing was prioritised")
	h.pr.ended = true
	if out := h.ok(t, "stop_priority", map[string]any{"id": 4}, "no longer prioritised"); out.Data["ended"] != true {
		t.Fatalf("%v", out.Data)
	}
	h.pr.answered = rescuer.Answered{Priority: rescuer.View{Step: "asked", Waiting: true}}
	h.ok(t, "answer_priority", map[string]any{"id": 4, "answer": "wait"}, "now at asked")
	h.fails(t, "answer_priority", map[string]any{"id": 4, "answer": "level"}, "level:")
	h.pr.answered = rescuer.Answered{Priority: view, Switched: &rescuer.Switch{To: rescuer.Side{Title: "Dune.1080p"},
		Downgrade: &domain.Downgrade{From: "2160p", To: "1080p", By: "x"}}}
	h.ok(t, "answer_priority", map[string]any{"id": 4, "answer": "level", "level": "1080p"}, "switched to Dune.1080p")
	if h.pr.answer != "level" || h.pr.level != "1080p" {
		t.Fatalf("%+v", h.pr)
	}
	at := time.Date(2026, 3, 10, 1, 0, 0, 0, time.UTC)
	h.pr.releases = rescuer.ReleasePage{Lines: []rescue.Line{{ReleaseID: "r", Grab: rescue.GrabConfirm}}, Page: 1, Pages: 2, Total: 6, SearchedAt: &at}
	h.ok(t, "list_priority_releases", map[string]any{"id": 4, "page": 1, "search": "wider"}, "6 releases, page 1 of 2")
	if h.pr.page != 1 || h.pr.search != "wider" {
		t.Fatalf("%+v", h.pr)
	}
	h.ok(t, "grab_priority_release", map[string]any{"id": 4, "releaseId": "r", "confirm": true}, "switched")
	if h.pr.release != "r" || !h.pr.confirm {
		t.Fatalf("%+v", h.pr)
	}
	h.pr.picked = rescuer.Picked{Added: &rescuer.View{Title: "Show.S01E02"}}
	h.ok(t, "grab_priority_release", map[string]any{"id": 4, "releaseId": "r"}, "grabbed and prioritised Show.S01E02")

	for _, c := range []struct {
		err  error
		want string
	}{
		{rescuer.ErrNotFound, "not_found: no such download"},
		{rescuer.NotEligibleError{Reason: "usenet"}, "not_eligible: usenet"},
		{rescuer.LimitError{Max: 3}, "limit: 3"},
		{errors.New("boom"), "boom"},
	} {
		h.pr.err = c.err
		h.fails(t, "prioritize_download", map[string]any{"id": 9}, c.want)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		err  error
		want string
	}{
		{"answer_priority", map[string]any{"id": 4, "answer": "wait"}, rescuer.ErrNoQuestion, "no_question:"},
		{"answer_priority", map[string]any{"id": 4, "answer": "wait"}, rescuer.ErrLevelGone, "level_gone:"},
		{"list_priority_releases", map[string]any{"id": 4, "search": "again"}, rescuer.BudgetError{RetryAt: at}, "budget: 2026-03-10T01:00:00Z"},
		{"grab_priority_release", map[string]any{"id": 4, "releaseId": "r"}, rescuer.ConfirmError{Summary: "Too small"}, "needs_confirm: Too small"},
		{"grab_priority_release", map[string]any{"id": 4, "releaseId": "r"}, rescuer.RefusedError{Reason: "unsafe"}, "refused: unsafe"},
		{"grab_priority_release", map[string]any{"id": 4, "releaseId": "r"}, rescuer.ErrUnknownRelease, "unknown_release:"},
		{"list_priorities", nil, rescuer.ErrNotFound, "not_found:"},
		{"stop_priority", map[string]any{"id": 4}, errors.New("disk"), "disk"},
	} {
		h.pr.err = c.err
		h.fails(t, c.tool, c.args, c.want)
	}

	d := h.s.d
	d.Priority = nil
	if New(d).byName["list_priorities"] != nil {
		t.Fatal("not wired: not listed")
	}
}

func TestInvokeTellsTheToolItsCaller(t *testing.T) {
	h := newHarness(t)
	if _, err := h.s.Invoke(context.Background(), "chatbot:phone", "prioritize_download", json.RawMessage(`{"id":9}`)); err != nil {
		t.Fatal(err)
	}
	if h.pr.by != "chatbot:phone" {
		t.Fatalf("by = %q", h.pr.by)
	}
	if callerOf(context.Background()) != "mcp" {
		t.Fatal("an unknown caller")
	}
}

func TestAnEmptyCallerIsTheMCPClient(t *testing.T) {
	if got := callerOf(withCaller(context.Background(), "")); got != "mcp" {
		t.Fatal(got)
	}
	if got := callerOf(withCaller(context.Background(), "chatbot:phone")); got != "chatbot:phone" {
		t.Fatal(got)
	}
}
