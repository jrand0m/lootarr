// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestRecycledRefsAndKind(t *testing.T) {
	tvRef := domain.ItemRef{Kind: domain.KindTV, ID: 5}
	withItems := moveRecord{Relink: &relink{Items: []domain.ItemRef{tvRef}}}
	empty := moveRecord{Relink: &relink{}}
	cases := []struct {
		name string
		ev   map[string]any
		m    moveRecord
		refs []domain.ItemRef
		kind domain.MediaKind
	}{
		{"relinked items first", map[string]any{"item": "movie:1", "kind": "movie"}, withItems, []domain.ItemRef{tvRef}, domain.KindTV},
		{"no relinked items", map[string]any{"item": "movie:1"}, empty, []domain.ItemRef{{Kind: domain.KindMovie, ID: 1}}, domain.KindMovie},
		{"kind before item", map[string]any{"item": "tv:3", "kind": "music"}, moveRecord{}, []domain.ItemRef{{Kind: domain.KindTV, ID: 3}}, domain.KindMusic},
		{"blank kind", map[string]any{"item": "music:3", "kind": ""}, moveRecord{}, []domain.ItemRef{{Kind: domain.KindMusic, ID: 3}}, domain.KindMusic},
		{"no item", map[string]any{}, moveRecord{}, nil, ""},
		{"bad id", map[string]any{"item": "movie:x"}, moveRecord{}, nil, domain.KindMovie},
		{"zero id", map[string]any{"item": "movie:0"}, moveRecord{}, nil, domain.KindMovie},
		{"id out of range", map[string]any{"item": "movie:99999999999999999999"}, moveRecord{}, nil, domain.KindMovie},
		{"no separator", map[string]any{"item": "12"}, moveRecord{}, nil, "12"},
	}
	for _, c := range cases {
		a := recycleAction(RuleUpgradeReplace, c.ev)
		if got := recycledRefs(a, c.m); !slices.Equal(got, c.refs) {
			t.Errorf("%s: refs %v", c.name, got)
		}
		if got := actionKind(a, c.m); got != c.kind {
			t.Errorf("%s: kind %q", c.name, got)
		}
	}
}

func TestRecycleActionNeedsARecycleRecord(t *testing.T) {
	x := recycleFixture(t)
	other, _ := x.e.runner.Apply(ctx, RuleItemDelete, rules.Candidate{Key: filepath.Join(x.e.lib, "none.mkv")})
	for name, id := range map[string]int64{"missing": 999} {
		if _, _, err := x.e.svc.recycleAction(ctx, id); !errors.Is(err, ErrRecycleNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, m, err := x.e.svc.recycleAction(ctx, x.action); err != nil || m.From != x.old {
		t.Errorf("recycled: %+v %v", m, err)
	}
	if other.ID == 0 {
		t.Fatal("no action for the file that is not there")
	}
	if _, _, err := x.e.svc.recycleAction(ctx, other.ID); !errors.Is(err, ErrRecycleNotFound) {
		t.Errorf("an action without a move record: %v", err)
	}
	moved := x.stored(t, x.action)
	moved.RuleID = "some.other.rule"
	foreign, err := x.e.st.Rules().AddAction(ctx, moved)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := x.e.svc.recycleAction(ctx, foreign); !errors.Is(err, ErrRecycleNotFound) {
		t.Errorf("another rule's action with a move record: %v", err)
	}
	broken := errors.New("disk read failed")
	x.e.svc.d.RuleStore = failingActions{x.e.svc.d.RuleStore, broken}
	if _, _, err := x.e.svc.recycleAction(ctx, x.action); !errors.Is(err, broken) || errors.Is(err, ErrRecycleNotFound) {
		t.Errorf("a failing read is its own error: %v", err)
	}
}

// failingActions is a rule store whose action reads fail.
type failingActions struct {
	RuleStore
	err error
}

func (f failingActions) Action(context.Context, int64) (store.RuleAction, bool, error) {
	return store.RuleAction{}, false, f.err
}

func TestRecycleEvidenceSkipsBlankTitlesAndUnheldFiles(t *testing.T) {
	e := newEnv(t)
	e.svc.d.Titles = func(context.Context, []domain.ItemRef) []domain.EventItem { return []domain.EventItem{{}} }
	ev := e.svc.recycleEvidence(ctx, CauseAdopt, domain.LibraryFile{ID: 3, Item: movieRef(), Path: "/nowhere"})
	if _, ok := ev["title"]; ok {
		t.Errorf("blank title kept: %v", ev)
	}
	e.svc.d.Titles = func(context.Context, []domain.ItemRef) []domain.EventItem { return nil }
	ev = e.svc.recycleEvidence(ctx, CauseAdopt, domain.LibraryFile{Item: movieRef(), Path: "/nowhere"})
	if _, ok := ev[evRelink]; ok {
		t.Errorf("a file no record holds has nothing to relink: %v", ev)
	}
}

func TestLinkedItems(t *testing.T) {
	plain := newEnv(t)
	tvFile := domain.LibraryFile{ID: 4, Item: domain.ItemRef{Kind: domain.KindTV, ID: 2}}
	if got := plain.svc.linkedItems(ctx, tvFile); !slices.Equal(got, []domain.ItemRef{tvFile.Item}) {
		t.Errorf("without TV: %v", got)
	}
	e, svc, eps := tvEnv(t, "")
	f, _ := e.st.Library().SaveFile(ctx, domain.LibraryFile{Item: eps[0].Ref(), Path: "/tv/a.mkv"})
	_ = svc.SetEpisodeFile(ctx, []int64{eps[0].ID, eps[1].ID}, f.ID)
	if got := e.svc.linkedItems(ctx, f); !slices.Equal(got, []domain.ItemRef{eps[0].Ref(), eps[1].Ref()}) {
		t.Errorf("every episode of the file: %v", got)
	}
	loose := domain.LibraryFile{ID: f.ID + 100, Item: eps[2].Ref()}
	if got := e.svc.linkedItems(ctx, loose); !slices.Equal(got, []domain.ItemRef{eps[2].Ref()}) {
		t.Errorf("no episode uses it: %v", got)
	}
	movie := domain.LibraryFile{ID: f.ID, Item: domain.ItemRef{Kind: domain.KindMovie, ID: eps[0].ID}}
	if got := e.svc.linkedItems(ctx, movie); !slices.Equal(got, []domain.ItemRef{movie.Item}) {
		t.Errorf("a movie file: %v", got)
	}
}

func TestRecycledRecordsAreDropped(t *testing.T) {
	x := recycleFixture(t)
	if _, ok, _ := x.e.st.Library().File(ctx, x.file.ID); ok {
		t.Fatal("the recycled file's record stayed")
	}
	deleted := x.e.rec.Of(domain.EvFileDeleted)
	if len(deleted) != 1 || len(deleted[0].Items) != 1 || deleted[0].Items[0].Ref != movieRef() {
		t.Fatalf("the deletion names the file's item: %+v", deleted)
	}
	loose := write(t, filepath.Join(x.e.mv.m.Path, "loose.mkv"), "loose")
	if _, err := x.e.svc.recycleFile(ctx, RuleUpgradeReplace, CauseRestore, domain.LibraryFile{Path: loose}); err != nil {
		t.Fatal(err)
	}
	deleted = x.e.rec.Of(domain.EvFileDeleted)
	if len(deleted) != 2 || len(deleted[1].Items) != 0 {
		t.Fatalf("a file no record holds names no item: %+v", deleted)
	}
}

func TestDeletedItemOfAnInactiveKindKeepsItsFiles(t *testing.T) {
	e := newEnv(t)
	e.payload(t, map[string]string{"movie.mkv": "x"})
	e.completed(t, 7)
	path := e.q.outcomes[0].Items[0].NewPaths[0]
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeShadow }
	e.svc.OnItemDeleted(ctx, domain.Event{Items: []domain.EventItem{e.mv.m.EventItem()}, Data: domain.ItemEventData{FilesDeleted: true}})
	if !exists(path) {
		t.Fatal("recycled in shadow mode")
	}
}

func TestPurgeTakesAFullBatch(t *testing.T) {
	e := newEnv(t)
	ids := make([]int64, MaxBatch)
	for i := range ids {
		ids[i] = int64(1000 + i)
	}
	if res, err := e.svc.Purge(ctx, ids, "user"); err != nil || len(res) != MaxBatch {
		t.Fatalf("%d %v", len(res), err)
	}
	if _, err := e.svc.Purge(ctx, append(ids, 1), "user"); !errors.Is(err, ErrBatch) {
		t.Fatalf("over the batch: %v", err)
	}
}

func TestPurgeCandidatesSkipGoneFiles(t *testing.T) {
	x := recycleFixture(t)
	x.e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + time.Hour) }
	if got, err := x.e.svc.purgeCandidates(ctx); err != nil || len(got) != 1 {
		t.Fatalf("present: %v %v", got, err)
	}
	_, m, _ := x.e.svc.recycleAction(ctx, x.action)
	if err := os.Remove(m.To); err != nil {
		t.Fatal(err)
	}
	if got, _ := x.e.svc.purgeCandidates(ctx); len(got) != 0 {
		t.Fatalf("gone: %v", got)
	}
}
