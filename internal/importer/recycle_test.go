// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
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

// recycleFix is a movie whose 720p file was recycled by an upgrade.
type recycleFix struct {
	e      *env
	old    string
	file   domain.LibraryFile
	action int64
}

func namedMovies(_ context.Context, refs []domain.ItemRef) []domain.EventItem {
	out := make([]domain.EventItem, len(refs))
	for i, r := range refs {
		out[i] = domain.EventItem{Ref: r}
		if r == movieRef() {
			out[i].Title = "Example Movie"
		}
	}
	return out
}

func recycleFixture(t *testing.T) recycleFix {
	t.Helper()
	e := newEnv(t)
	e.rooted()
	e.svc.d.Titles = namedMovies
	old := write(t, filepath.Join(e.mv.m.Path, "Example Movie (2021) [HDTV-720p].mkv"), "old!")
	f, err := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: movieRef(), Path: old, Quality: "hdtv-720p", Group: "OLD", Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	e.mv.m.FileID = f.ID
	id, err := e.svc.recycleFile(ctx, RuleUpgradeReplace, CauseUpgrade, f)
	if err != nil || exists(old) {
		t.Fatalf("recycle: %v", err)
	}
	e.mv.m.FileID = 0
	return recycleFix{e: e, old: old, file: f, action: id}
}

func (x recycleFix) stored(t *testing.T, id int64) store.RuleAction {
	t.Helper()
	a, ok, err := x.e.st.Rules().Action(ctx, id)
	if err != nil || !ok {
		t.Fatalf("action %d: %v", id, err)
	}
	return a
}

func TestRecycleRecordsWhatTheFileWas(t *testing.T) {
	x := recycleFixture(t)
	a := x.stored(t, x.action)
	ev := a.Evidence
	if ev["item"] != "movie:1" || ev["quality"] != "hdtv-720p" || ev["title"] != "Example Movie" || ev["size"] != float64(4) ||
		ev["kind"] != "movie" || ev["cause"] != "upgrade" {
		t.Fatalf("evidence %+v", ev)
	}
	e := newEnv(t)
	e.rooted()
	path := write(t, filepath.Join(e.lib, "d.mkv"), "x")
	f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: movieRef(), Path: path})
	e.svc.OnItemDeleted(ctx, domain.Event{Items: []domain.EventItem{{Ref: movieRef()}}, Data: domain.ItemEventData{FilesDeleted: true}})
	acts, _, _ := e.runner.Actions(ctx, 0, 5)
	if len(acts) != 1 || acts[0].Evidence["cause"] != "delete" || acts[0].Evidence["title"] != nil || exists(path) {
		t.Fatalf("item delete without names: %+v (file %d)", acts, f.ID)
	}
}

func TestTheAutomaticPurgeClosesAndLogsEachEntry(t *testing.T) {
	x := recycleFixture(t)
	e := x.e
	logs := e.logTo()
	recycled := x.stored(t, x.action)
	var m moveRecord
	_ = jsonUnmarshal(recycled.Undo, &m)
	if counts, _ := e.runner.Run(ctx, RuleRecyclePurge); counts[rules.ClassActed] != 0 {
		t.Fatal("a fresh entry is purged")
	}
	e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + time.Hour) }
	counts, err := e.runner.Run(ctx, RuleRecyclePurge)
	if err != nil || counts[rules.ClassActed] != 1 || exists(m.To) || exists(filepath.Dir(m.To)) {
		t.Fatalf("live purge: %v %v", counts, err)
	}
	if a := x.stored(t, x.action); a.Status != rules.StatusPurged || a.UndoAvailable {
		t.Fatalf("recycle action after the purge: %+v", a)
	}
	if !strings.Contains(logs.String(), "recycled file purged") || !strings.Contains(logs.String(), m.To) {
		t.Errorf("log: %s", logs)
	}
	acted := e.rec.Of(domain.EvRuleActed)
	last := acted[len(acted)-1].Data.(domain.RuleEventData)
	if last.RuleID != RuleRecyclePurge || last.Evidence["from"] != x.old {
		t.Errorf("history: %+v", last)
	}
}

func TestTheDryRunPurgeOnlyRecords(t *testing.T) {
	x := recycleFixture(t)
	e := x.e
	e.runner.SetModes(map[string]rules.Mode{RuleRecyclePurge: rules.ModeDryRun})
	e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + time.Hour) }
	counts, err := e.runner.Run(ctx, RuleRecyclePurge)
	var m moveRecord
	_ = jsonUnmarshal(x.stored(t, x.action).Undo, &m)
	if err != nil || counts[rules.ClassWouldAct] != 1 || !exists(m.To) || x.stored(t, x.action).Status != "acted" {
		t.Fatalf("dry-run: %v %v", counts, err)
	}
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }

func TestRecycleFolderEntriesAreOneFilePerFolder(t *testing.T) {
	x := recycleFixture(t)
	var m moveRecord
	_ = jsonUnmarshal(x.stored(t, x.action).Undo, &m)
	entries, _ := os.ReadDir(filepath.Dir(m.To))
	if len(entries) != 1 || m.Relink == nil || m.Relink.Items[0] != movieRef() || m.Relink.File.Quality != "hdtv-720p" {
		t.Fatalf("entry %v relink %+v", entries, m.Relink)
	}
}
