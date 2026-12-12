// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
)

func TestPurgeDeletesOnlyTheChosenEntries(t *testing.T) {
	x := recycleFixture(t)
	e := x.e
	e.runner.SetModes(map[string]rules.Mode{RuleRecyclePurge: rules.ModeDryRun}) // the owner purges anyway
	keep := write(t, filepath.Join(e.lib, "Keep", "k.mkv"), "keep")
	kept, _ := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: keep})
	gone := write(t, filepath.Join(e.lib, "Gone", "g.mkv"), "gone")
	goneAct, _ := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: gone})
	var mg, mx, mk moveRecord
	_ = jsonUnmarshal(x.stored(t, goneAct.ID).Undo, &mg)
	_ = jsonUnmarshal(x.stored(t, x.action).Undo, &mx)
	_ = jsonUnmarshal(x.stored(t, kept.ID).Undo, &mk)
	_ = os.RemoveAll(filepath.Dir(mg.To))
	logs := e.logTo()
	res, err := e.svc.Purge(ctx, []int64{x.action, goneAct.ID, 999}, "user")
	if err != nil || len(res) != 3 {
		t.Fatal(res, err)
	}
	if res[0].Outcome != PurgePurged || res[0].Size != 4 || res[1].Outcome != PurgeAlreadyGone || res[1].Size != 0 || res[2].Outcome != PurgeNotFound {
		t.Fatalf("%+v", res)
	}
	if exists(filepath.Dir(mx.To)) || !exists(mk.To) {
		t.Fatal("deleted the wrong entries")
	}
	for _, id := range []int64{x.action, goneAct.ID} {
		if a := x.stored(t, id); a.Status != rules.StatusPurged {
			t.Errorf("action %d: %s", id, a.Status)
		}
	}
	deleted := e.rec.Of(domain.EvFileDeleted)
	var purged []domain.Event
	for _, ev := range deleted {
		if ev.Data.(domain.FileEventData).Reason == "purged" {
			purged = append(purged, ev)
		}
	}
	if len(purged) != 2 || purged[0].Actor != "user" || purged[0].Data.(domain.FileEventData).RecyclePath != mx.To {
		t.Fatalf("history %+v", purged)
	}
	if strings.Count(logs.String(), "recycled file purged") != 2 {
		t.Errorf("log: %s", logs)
	}
	if res, _ := e.svc.Purge(ctx, []int64{x.action}, "user"); res[0].Outcome != PurgeNotFound {
		t.Errorf("purged twice: %+v", res)
	}
}

func TestPurgeRefusals(t *testing.T) {
	x := recycleFixture(t)
	e := x.e
	if _, err := e.svc.Purge(ctx, nil, "user"); !errors.Is(err, ErrBatch) {
		t.Error("an empty batch")
	}
	if _, err := e.svc.Purge(ctx, make([]int64, MaxBatch+1), "user"); !errors.Is(err, ErrBatch) {
		t.Error("a batch over the limit")
	}
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeDisabled }
	if res, _ := e.svc.Purge(ctx, []int64{x.action}, "user"); res[0].Outcome != PurgeKindInactive {
		t.Errorf("inactive: %+v", res)
	}
	e.svc.d.Modes = nil
	root := filepath.Join(e.lib, "unmounted")
	e.svc.d.Roots = func() []string { return []string{root, e.lib} }
	id := recycleInto(t, x, root)
	if res, _ := e.svc.Purge(ctx, []int64{id}, "user"); res[0].Outcome != PurgeUnavailable {
		t.Errorf("unavailable: %+v", res)
	}
	if a := x.stored(t, id); a.Status != "acted" {
		t.Errorf("an unavailable entry changed: %+v", a)
	}
}
