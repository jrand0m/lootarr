// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// away takes a folder of the env (and the movie library) away while set.
func (e *env) away(folder string) *bool {
	gone := true
	e.svc.d.Storage = testkit.TakeAway(&gone, folder, domain.KindMovie)
	return &gone
}

func TestAnImportWaitsForItsStorage(t *testing.T) {
	e := newEnv(t)
	gone := e.away(e.dl)
	e.payload(t, map[string]string{"movie.mkv": "x"})
	e.completed(t, 7)
	if len(e.q.outcomes) != 0 || e.q.d.State != domain.StateCompleted {
		t.Fatalf("%+v %s", e.q.outcomes, e.q.d.State)
	}
	*gone = false
	e.completed(t, 7)
	if len(e.q.outcomes) != 1 || e.q.outcomes[0].Status != domain.ImportImported {
		t.Fatalf("%+v", e.q.outcomes)
	}
}

func TestAnImportThatLosesItsStorageIsNotAFailure(t *testing.T) {
	e := newEnv(t)
	lost := errors.New("away")
	var asked []string
	e.svc.d.Confirm = func(_ context.Context, k domain.MediaKind, paths ...string) error {
		asked = append([]string{string(k)}, paths...)
		return lost
	}
	e.q.d.ContentPath = filepath.Join(e.dl, "gone")
	e.q.d.Kind = domain.KindMovie
	e.completed(t, 7)
	o := e.q.outcomes[0]
	if o.Status != domain.ImportBlocked || o.ReasonCode != ReasonStorage {
		t.Fatalf("%+v", o)
	}
	if len(e.rec.Of(domain.EvImportBlocked)) != 0 {
		t.Fatal("the user hears about the storage, not about each import")
	}
	if len(asked) != 3 || asked[0] != "movie" || asked[1] != e.dl || asked[2] != e.q.d.ContentPath {
		t.Fatalf("asked about %v", asked)
	}
	lost = nil
	e.completed(t, 8)
	if o := e.q.outcomes[1]; o.ReasonCode != "path-not-found" || len(e.rec.Of(domain.EvImportBlocked)) != 1 {
		t.Fatalf("%+v", o)
	}
}

func TestOnlyWhatStorageExplainsIsExplained(t *testing.T) {
	s := New(Deps{Confirm: func(context.Context, domain.MediaKind, ...string) error { return errors.New("away") }})
	of := func(st domain.ImportStatus, unsafe ...string) result {
		return result{outcome: domain.ImportOutcome{Status: st, ReasonCode: "x"}, unsafe: unsafe}
	}
	for _, c := range []struct {
		in     result
		status domain.ImportStatus
		reason string
	}{
		{of(domain.ImportImported), domain.ImportImported, "x"},
		{of(domain.ImportFailed, "virus.exe"), domain.ImportFailed, "x"},
		{of(domain.ImportFailed), domain.ImportBlocked, ReasonStorage},
		{of(domain.ImportPartial), domain.ImportPartial, ReasonStorage},
	} {
		if got := s.explain(ctx, store.StoredDownload{}, c.in).outcome; got.Status != c.status || got.ReasonCode != c.reason {
			t.Errorf("%+v → %+v", c.in.outcome, got)
		}
	}
}

func TestTheRecycleAreaIsLeftAloneWhileItsStorageIsAway(t *testing.T) {
	x := recycleFixture(t)
	x.e.svc.d.Now = func() time.Time { return time.Now().Add(RecycleKeep + time.Hour) }
	gone := x.e.away(x.e.lib)
	if c, err := x.e.svc.purgeCandidates(ctx); err != nil || len(c) != 0 {
		t.Fatalf("%v %v", c, err)
	}
	if r, _ := x.e.svc.Purge(ctx, []int64{x.action}, "user"); r[0].Outcome != PurgeUnavailable {
		t.Fatalf("%+v", r)
	}
	if _, err := x.e.svc.Restore(ctx, x.action, false, "user"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	if err := x.e.svc.undoRecycle(ctx, x.stored(t, x.action).Undo); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	*gone = false
	c, err := x.e.svc.purgeCandidates(ctx)
	if err != nil || len(c) != 1 {
		t.Fatalf("%v %v", c, err)
	}
	*gone = true
	if _, err := x.e.runner.Run(ctx, RuleRecyclePurge); err != nil {
		t.Fatal(err)
	}
	if !exists(c[0].Key) {
		t.Fatal("purged while the storage is away")
	}
}

func TestAMoveWaitsForBothFolders(t *testing.T) {
	e := newEnv(t)
	file := e.imported(t)
	from, to := e.mv.m.Path, filepath.Join(filepath.Dir(e.lib), "other", "x")
	for _, folder := range []string{from, filepath.Dir(to)} {
		gone := e.away(folder)
		if _, err := e.svc.MoveItem(ctx, e.mv.m.Ref(), from, to); !errors.Is(err, domain.ErrStorageAway) {
			t.Fatal(err)
		}
		*gone = false
	}
	if f, _, _ := e.st.Library().File(ctx, e.mv.m.FileID); f.Path != file {
		t.Fatalf("the record moved without the file: %s", f.Path)
	}
}

func TestAdoptingWaitsForTheLibrary(t *testing.T) {
	e := newEnv(t)
	e.rooted()
	p := write(t, filepath.Join(e.mv.m.Path, "hand.mkv"), "x")
	gone := e.away("/elsewhere")
	req := AdoptRequest{Path: p, Items: []domain.ItemRef{movieRef()}, Actor: "user", Cause: CauseAdopt}
	if r := e.svc.Adopt(ctx, req); r.Outcome != AdoptStateChanged || r.Message != testkit.AwayError("/elsewhere").Error() {
		t.Fatalf("%+v", r)
	}
	*gone = false
	if r := e.svc.Adopt(ctx, req); r.Outcome != AdoptAdopted {
		t.Fatalf("%+v", r)
	}
}

func TestAFileInTheDataFolderIsNotPutBackIntoALostLibrary(t *testing.T) {
	e := newEnv(t)
	e.rooted()
	gone := e.away(e.lib)
	m := moveRecord{From: filepath.Join(e.lib, "a.mkv"), To: write(t, filepath.Join(t.TempDir(), "a.mkv"), "x")}
	if err := e.svc.canPutBack(ctx, m); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	*gone = false
	write(t, filepath.Join(e.lib, "other.mkv"), "x") // an empty library cannot be trusted
	if err := e.svc.canPutBack(ctx, m); err != nil {
		t.Fatal(err)
	}
}
