// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestIgnoreHidesAnEntryAndStopIgnoringListsItAgain(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	id := f.entry(p).ID
	res, err := f.svc.SetIgnored(t.Context(), []int64{id, 999}, true, "user")
	if err != nil || len(res) != 1 || res[0] != (IgnoreResult{ID: id, Ignored: true}) {
		t.Fatalf("%+v %v", res, err)
	}
	listed := func(ignored bool) int {
		list, _, err := f.svc.List(t.Context(), store.UnmappedQuery{Ignored: ignored, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if listed(false) != 0 || listed(true) != 1 {
		t.Error("an ignored entry lists only under the ignored filter")
	}
	if _, err := f.svc.SetIgnored(t.Context(), []int64{id}, true, "user"); err != nil {
		t.Fatal(err)
	}
	f.scan() // later scans keep the flag
	if !f.entry(p).Ignored || f.logged("unmapped file ignored") != 1 {
		t.Errorf("flag kept, one log line: %s", f.log)
	}
	if _, err := f.svc.SetIgnored(t.Context(), []int64{id}, false, "user"); err != nil {
		t.Fatal(err)
	}
	if listed(false) != 1 || f.logged("unmapped file listed again") != 1 {
		t.Error("stop ignoring lists it again at once")
	}
	evs := f.bus.Of(domain.EvUnmappedIgnored)
	if len(evs) != 2 || evs[0].Actor != "user" {
		t.Fatalf("events %+v", evs)
	}
	d0, d1 := evs[0].Data.(domain.UnmappedEventData), evs[1].Data.(domain.UnmappedEventData)
	if d0.Path != p || d0.Root != f.movies || !*d0.Ignored || *d1.Ignored {
		t.Errorf("data %+v %+v", d0, d1)
	}
}

func TestIgnoreTakesOneToAHundredIDs(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.SetIgnored(t.Context(), nil, true, "user"); !errors.Is(err, ErrBatch) {
		t.Errorf("empty: %v", err)
	}
	if _, err := f.svc.SetIgnored(t.Context(), make([]int64, MaxBatch+1), true, "user"); !errors.Is(err, ErrBatch) {
		t.Errorf("too many: %v", err)
	}
	if res, err := f.svc.SetIgnored(t.Context(), make([]int64, MaxBatch), true, "user"); err != nil || len(res) != 0 {
		t.Errorf("a full batch of unknown ids: %v %v", res, err)
	}
}
