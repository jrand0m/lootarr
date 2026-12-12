// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/rules"
)

func TestRecycleRulesDescribeThemselves(t *testing.T) {
	e := newEnv(t)
	want := map[string]rules.RuleInfo{
		RuleUpgradeReplace: {Description: "Moves the file an upgrade replaced to the recycle area", Subject: "file",
			Trigger: "when an upgrade replaces a library file", Reversible: true},
		RuleItemDelete: {Description: "Moves the files of a deleted item to the recycle area", Subject: "file",
			Trigger: "when an item is deleted with its files", Reversible: true},
		RuleRecyclePurge: {Description: "Deletes recycled files older than 7 days", Subject: "file", Cap: 100},
	}
	for id, w := range want {
		got, ok := e.runner.Info(id)
		if !ok || got.Description != w.Description || got.Subject != w.Subject || got.Trigger != w.Trigger ||
			got.Reversible != w.Reversible || got.Cap != w.Cap {
			t.Errorf("%s: %+v", id, got)
		}
	}
}

func TestPurgeEvidenceCarriesItsLimit(t *testing.T) {
	e := newEnv(t)
	path := write(t, filepath.Join(e.lib, "Old (2001)", "old.mkv"), "old")
	if a, err := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: path}); err != nil || a.Status != "acted" {
		t.Fatal(a, err)
	}
	e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + 49*time.Hour) }
	if _, err := e.runner.Run(ctx, RuleRecyclePurge); err != nil {
		t.Fatal(err)
	}
	acts, _, _ := e.runner.ActionViews(ctx, rules.ActionFilter{Rule: RuleRecyclePurge}, 0, 1)
	if len(acts) != 1 {
		t.Fatal(acts)
	}
	ev := acts[0].Evidence
	limits, _ := ev["limits"].(map[string]any)
	if ev["recycledAt"] == nil || ev["from"] != path || limits["ageDays"] != float64(7) || ev["ageDays"] != float64(9) {
		t.Fatalf("%+v", ev)
	}
}

func TestPurgeSkipsARecycledFileThatIsAlreadyGone(t *testing.T) {
	e := newEnv(t)
	path := write(t, filepath.Join(e.lib, "Gone (2002)", "gone.mkv"), "gone")
	a, err := e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: path})
	if err != nil || a.Status != "acted" {
		t.Fatal(a, err)
	}
	var m moveRecord
	if err := json.Unmarshal([]byte(a.Undo), &m); err != nil || os.Remove(m.To) != nil {
		t.Fatalf("recycled copy %q: %v", m.To, err)
	}
	e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + time.Hour) }
	counts, err := e.runner.Run(ctx, RuleRecyclePurge)
	if err != nil || len(counts) != 0 {
		t.Fatal(counts, err)
	}
}
