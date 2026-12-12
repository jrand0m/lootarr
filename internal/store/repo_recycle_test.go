// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"database/sql"
	"slices"
	"testing"
	"time"
)

// action stores one rule action with the given status and returns its id.
func action(t *testing.T, st *Store, rule, status, candidate, undo string, ev map[string]any, at time.Time) int64 {
	t.Helper()
	r := st.Rules()
	run, err := r.StartRun(ctx, rule, "live", at)
	must(t, err)
	id, err := r.AddAction(ctx, RuleAction{RunID: run, RuleID: rule, Mode: "live", Candidate: candidate, Classification: "acted",
		Evidence: ev, Undo: undo, Status: status, CreatedAt: at})
	must(t, err)
	return id
}

func ids(list []RuleAction) []int64 {
	out := []int64{}
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func TestRecycledListsActedRecycleActionsNewestFirst(t *testing.T) {
	st := open(t, t.TempDir())
	up := action(t, st, "upgradereplace", "acted", "/m/D/d.mkv", `{"from":"/m/D/d.mkv","to":"/m/.r/1/d.mkv"}`,
		map[string]any{"item": "movie:7", "title": "Dockside", "cause": "upgrade", "size": 10}, t0)
	del := action(t, st, "itemdelete", "acted", "/tv/S/e.mkv", `{"from":"/tv/S/e.mkv","to":"/tv/.r/2/e.mkv"}`,
		map[string]any{"item": "tv:3", "title": "Show S01E01", "size": 20}, t0.Add(time.Hour))
	res := action(t, st, "upgradereplace", "acted", "/m/H/h.mkv", `{"from":"/m/H/h.mkv","to":"/m/.r/3/h.mkv"}`,
		map[string]any{"item": "movie:8", "title": "Harbour", "cause": "restore", "size": 30}, t0.Add(2*time.Hour))
	action(t, st, "upgradereplace", "undone", "/m/x.mkv", `{}`, nil, t0)
	action(t, st, "upgradereplace", "purged", "/m/y.mkv", `{}`, nil, t0)
	action(t, st, "recyclepurge", "acted", "/m/.r/9/z.mkv", ``, nil, t0)
	action(t, st, "deadrelease", "acted", "x", ``, nil, t0)
	r := st.Rules()
	list := func(q RecycleQuery) []int64 {
		t.Helper()
		if q.Limit == 0 {
			q.Limit = 50
		}
		got, _, err := r.Recycled(ctx, q)
		must(t, err)
		return ids(got)
	}
	cases := map[string]struct {
		q    RecycleQuery
		want []int64
	}{
		"all":              {RecycleQuery{}, []int64{res, del, up}},
		"item deleted":     {RecycleQuery{Reason: "item-deleted"}, []int64{del}},
		"upgrade replaced": {RecycleQuery{Reason: "upgrade-replaced"}, []int64{up}},
		"restore":          {RecycleQuery{Reason: "restore"}, []int64{res}},
		"adopt":            {RecycleQuery{Reason: "adopt"}, []int64{}},
		"kind":             {RecycleQuery{Kind: "tv"}, []int64{del}},
		"q path":           {RecycleQuery{Q: "H/H.MKV"}, []int64{res}},
		"q title":          {RecycleQuery{Q: "docks"}, []int64{up}},
	}
	for name, c := range cases {
		if got := list(c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v want %v", name, got, c.want)
		}
	}
	first, next, err := r.Recycled(ctx, RecycleQuery{Limit: 2})
	must(t, err)
	if !slices.Equal(ids(first), []int64{res, del}) || next != del {
		t.Fatalf("first page %v next %d", ids(first), next)
	}
	rest, next, _ := r.Recycled(ctx, RecycleQuery{Limit: 2, Cursor: next})
	if !slices.Equal(ids(rest), []int64{up}) || next != 0 {
		t.Errorf("second page %v next %d", ids(rest), next)
	}
	count, size, err := r.RecycledTotals(ctx)
	must(t, err)
	if count != 3 || size != 60 {
		t.Errorf("totals: %d files, %d bytes", count, size)
	}
}

func TestSetStatusAndPurgedIsNotUndoable(t *testing.T) {
	st := open(t, t.TempDir())
	id := action(t, st, "upgradereplace", "acted", "/m/a", `{"from":"/m/a","to":"/m/.r/1/a"}`, nil, t0)
	other := action(t, st, "upgradereplace", "acted", "/m/b", `{"from":"/m/b","to":"/m/.r/2/b"}`, nil, t0)
	r := st.Rules()
	must(t, r.SetStatus(ctx, id, "purged"))
	a, _, err := r.Action(ctx, id)
	must(t, err)
	if a.Status != "purged" || a.UndoAvailable {
		t.Errorf("purged action: %+v", a)
	}
	b, _, _ := r.Action(ctx, other)
	if b.Status != "acted" || !b.UndoAvailable {
		t.Errorf("other action changed: %+v", b)
	}
}

// The backfill closes recycle actions whose file the automatic purge
// already deleted and leaves every other row alone.
func TestRecyclePurgedBackfill(t *testing.T) {
	st := open(t, t.TempDir())
	gone := action(t, st, "upgradereplace", "acted", "/m/a", `{"from":"/m/a","to":"/m/.r/1/a"}`, nil, t0)
	goneDel := action(t, st, "itemdelete", "acted", "/m/b", `{"from":"/m/b","to":"/m/.r/2/b"}`, nil, t0)
	kept := action(t, st, "upgradereplace", "acted", "/m/c", `{"from":"/m/c","to":"/m/.r/3/c"}`, nil, t0)
	dry := action(t, st, "upgradereplace", "acted", "/m/d", `{"from":"/m/d","to":"/m/.r/4/d"}`, nil, t0)
	undone := action(t, st, "upgradereplace", "undone", "/m/e", `{"from":"/m/e","to":"/m/.r/5/e"}`, nil, t0)
	action(t, st, "recyclepurge", "acted", "/m/.r/1/a", "", nil, t0)
	action(t, st, "recyclepurge", "acted", "/m/.r/2/b", "", nil, t0)
	action(t, st, "recyclepurge", "would-act", "/m/.r/4/d", "", nil, t0)
	action(t, st, "recyclepurge", "acted", "/m/.r/5/e", "", nil, t0)
	body, err := migrationFS.ReadFile("migrations/0471_recycle_purged.sql")
	must(t, err)
	must(t, st.Write(ctx, func(tx *sql.Tx) error { _, err := tx.ExecContext(ctx, string(body)); return err }))
	want := map[int64]string{gone: "purged", goneDel: "purged", kept: "acted", dry: "acted", undone: "undone"}
	for id, status := range want {
		a, _, err := st.Rules().Action(ctx, id)
		must(t, err)
		if a.Status != status {
			t.Errorf("action %d: %s, want %s", id, a.Status, status)
		}
	}
}
