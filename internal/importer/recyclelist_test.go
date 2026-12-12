// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

var day0 = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// facts answers every question about the file system from sets.
func facts(purge rules.Mode, missing, unreachable, present map[string]bool, inactive domain.MediaKind) rowFacts {
	return rowFacts{purge: purge,
		reachable: func(p string) bool { return !unreachable[p] },
		exists:    func(p string) bool { return present[p] || (!missing[p] && p != "/m/D/d.mkv") },
		size:      func(string) int64 { return 77 },
		active:    func(k domain.MediaKind) bool { return k != inactive },
		titles: func(refs []domain.ItemRef) []domain.EventItem {
			out := make([]domain.EventItem, len(refs))
			for i, r := range refs {
				out[i] = domain.EventItem{Ref: r}
				if r.ID == 5 {
					out[i].Title = "Now Named"
				}
			}
			return out
		}}
}

func recycleAction(rule string, ev map[string]any) store.RuleAction {
	return store.RuleAction{ID: 41, RuleID: rule, Status: "acted", Evidence: ev, CreatedAt: day0}
}

var dMove = moveRecord{From: "/m/D/d.mkv", To: "/m/.lootarr-recycle/1/d.mkv"}

func TestRecycledFileReasons(t *testing.T) {
	f := facts(rules.ModeDryRun, nil, nil, nil, "")
	cases := map[string]store.RuleAction{
		ReasonItemDeleted:     recycleAction(RuleItemDelete, map[string]any{"cause": "delete"}),
		ReasonUpgradeReplaced: recycleAction(RuleUpgradeReplace, map[string]any{}),
		ReasonRestore:         recycleAction(RuleUpgradeReplace, map[string]any{"cause": "restore"}),
		ReasonAdopt:           recycleAction(RuleUpgradeReplace, map[string]any{"cause": "adopt"}),
	}
	for want, a := range cases {
		if got := recycledFile(a, dMove, f).Reason; got != want {
			t.Errorf("%s: %s", want, got)
		}
	}
	if got := recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{"cause": "upgrade"}), dMove, f).Reason; got != ReasonUpgradeReplaced {
		t.Errorf("upgrade cause: %s", got)
	}
}

func TestRecycledFileExpiry(t *testing.T) {
	a := recycleAction(RuleUpgradeReplace, map[string]any{"item": "movie:12"})
	for _, mode := range []rules.Mode{rules.ModeOff, rules.ModeDryRun} {
		if r := recycledFile(a, dMove, facts(mode, nil, nil, nil, "")); !r.Kept || r.ExpiresAt != nil {
			t.Errorf("%s: %+v", mode, r)
		}
	}
	r := recycledFile(a, dMove, facts(rules.ModeLive, nil, nil, nil, ""))
	if r.Kept || r.ExpiresAt == nil || !r.ExpiresAt.Equal(day0.Add(7*24*time.Hour)) {
		t.Errorf("live: %+v", r)
	}
}

func TestRecycledFileAvailability(t *testing.T) {
	a := recycleAction(RuleUpgradeReplace, map[string]any{"item": "movie:12", "kind": "movie"})
	cases := map[string]struct {
		f          rowFacts
		want       string
		restorable bool
	}{
		"available":   {facts(rules.ModeLive, nil, nil, nil, ""), Available, true},
		"unavailable": {facts(rules.ModeLive, nil, map[string]bool{dMove.To: true}, nil, ""), Unavailable, false},
		"gone":        {facts(rules.ModeLive, map[string]bool{dMove.To: true}, nil, nil, ""), Gone, false},
		"inactive":    {facts(rules.ModeLive, nil, nil, nil, domain.KindMovie), Available, false},
	}
	for name, c := range cases {
		r := recycledFile(a, dMove, c.f)
		if r.Availability != c.want || r.Restorable != c.restorable {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := recycledFile(a, dMove, facts(rules.ModeLive, nil, nil, nil, "")); r.Occupied {
		t.Error("a free original path is occupied")
	}
	if r := recycledFile(a, dMove, facts(rules.ModeLive, nil, nil, map[string]bool{dMove.From: true}, "")); !r.Occupied {
		t.Error("a file at the original path is not seen")
	}
}

func TestRecycledFileNamesAndSizes(t *testing.T) {
	f := facts(rules.ModeLive, nil, nil, nil, "")
	r := recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{"item": "movie:12", "title": "Dockside", "size": float64(9)}), dMove, f)
	if len(r.Items) != 1 || r.Items[0].Title != "Dockside" || r.Items[0].Ref != (domain.ItemRef{Kind: domain.KindMovie, ID: 12}) ||
		r.Size != 9 || r.Kind != domain.KindMovie || r.ID != 41 || r.OriginalPath != dMove.From || r.RecyclePath != dMove.To ||
		!r.RecycledAt.Equal(day0) {
		t.Errorf("recorded: %+v", r)
	}
	if r := recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{"item": "movie:5"}), dMove, f); r.Items[0].Title != "Now Named" || r.Size != 77 {
		t.Errorf("resolved: %+v", r)
	}
	if r := recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{"item": "movie:12"}), dMove, f); r.Items[0].Title != "Movie #12" {
		t.Errorf("fallback: %+v", r.Items)
	}
	if r := recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{"item": "tv:3"}), dMove, f); r.Items[0].Title != "Episode #3" || r.Kind != domain.KindTV {
		t.Errorf("episode fallback: %+v", r)
	}
	if r := recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{}), dMove, f); len(r.Items) != 0 || r.Items == nil {
		t.Errorf("no item: %+v", r.Items)
	}
	eps := moveRecord{From: dMove.From, To: dMove.To, Relink: &relink{Items: []domain.ItemRef{{Kind: domain.KindTV, ID: 5}, {Kind: domain.KindTV, ID: 6}}}}
	r = recycledFile(recycleAction(RuleUpgradeReplace, map[string]any{"item": "tv:5", "title": "ignored for two"}), eps, f)
	if len(r.Items) != 2 || r.Items[0].Title != "Now Named" || r.Items[1].Title != "Episode #6" {
		t.Errorf("episodes: %+v", r.Items)
	}
}

func TestRecycledPageAndSummary(t *testing.T) {
	x := recycleFixture(t)
	e := x.e
	second := write(t, filepath.Join(e.lib, "Other", "o.mkv"), "other file")
	_, _ = e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: second, Evidence: map[string]any{"item": "movie:9", "size": 10}})
	list, next, err := e.svc.Recycled(ctx, RecycleQuery{RecycleQuery: store.RecycleQuery{Limit: 50}})
	if err != nil || len(list) != 2 || next != 0 || list[0].Reason != ReasonItemDeleted || list[1].ID != x.action ||
		list[1].Items[0].Title != "Example Movie" || list[1].Availability != Available || !list[1].Restorable || list[1].Kept {
		t.Fatalf("page %+v %d %v", list, next, err)
	}
	only, _, _ := e.svc.Recycled(ctx, RecycleQuery{RecycleQuery: store.RecycleQuery{Reason: ReasonUpgradeReplaced, Limit: 50}})
	if len(only) != 1 || only[0].ID != x.action {
		t.Errorf("reason filter: %+v", only)
	}
	if gone, _, _ := e.svc.Recycled(ctx, RecycleQuery{Availability: Gone, RecycleQuery: store.RecycleQuery{Limit: 50}}); len(gone) != 0 {
		t.Errorf("availability filter: %+v", gone)
	}
	s, err := e.svc.RecycleSummary(ctx)
	if err != nil || s.Count != 2 || s.Size != 14 || s.PurgeMode != "live" || s.KeepDays != 7 {
		t.Errorf("summary %+v %v", s, err)
	}
}
