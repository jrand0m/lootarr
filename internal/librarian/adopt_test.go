// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
)

var movie1 = domain.ItemRef{Kind: domain.KindMovie, ID: 1}

func TestAdoptUsesTheTopSuggestionOrTheGivenItems(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	q := f.file(f.movies, "Other.mkv")
	f.scan()
	other := domain.ItemRef{Kind: domain.KindMovie, ID: 5}
	f.adopter.res = importer.AdoptResult{Outcome: importer.AdoptAdopted, Replaced: []string{"/old/Dockside.mkv"}}
	res, err := f.svc.Adopt(t.Context(), []AdoptEntry{{ID: f.entry(p).ID}, {ID: f.entry(q).ID, Items: []domain.ItemRef{other}}}, true, "user")
	if err != nil || len(res) != 2 || res[0].Outcome != importer.AdoptAdopted || res[1].Outcome != importer.AdoptAdopted {
		t.Fatalf("%+v %v", res, err)
	}
	r0, r1 := f.adopter.reqs[0], f.adopter.reqs[1]
	if r0.Path != p || !slices.Equal(r0.Items, []domain.ItemRef{movie1}) || !r0.Replace || r0.Actor != "user" || r0.Cause != importer.CauseAdopt {
		t.Errorf("first request %+v", r0)
	}
	if !slices.Equal(r1.Items, []domain.ItemRef{other}) {
		t.Errorf("given items %+v", r1)
	}
	if len(f.entries()) != 0 {
		t.Error("adopted entries leave the list")
	}
	evs := f.bus.Of(domain.EvUnmappedAdopted)
	if len(evs) != 2 || evs[0].Actor != "user" || evs[0].Items[0].Ref != movie1 {
		t.Fatalf("events %+v", evs)
	}
	d0, d1 := evs[0].Data.(domain.UnmappedEventData), evs[1].Data.(domain.UnmappedEventData)
	if d0.Path != p || d0.Root != f.movies || d0.Confidence != "high" || d0.ReplacedPath != "/old/Dockside.mkv" || d1.Confidence != "" {
		t.Errorf("data %+v %+v", d0, d1)
	}
}

func TestAdoptWithTheItemsOfASuggestionKeepsItsConfidence(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	if _, err := f.svc.Adopt(t.Context(), []AdoptEntry{{ID: f.entry(p).ID, Items: []domain.ItemRef{movie1}}}, false, "user"); err != nil {
		t.Fatal(err)
	}
	if d := f.bus.Of(domain.EvUnmappedAdopted)[0].Data.(domain.UnmappedEventData); d.Confidence != "high" || d.ReplacedPath != "" {
		t.Errorf("data %+v", d)
	}
}

func TestAdoptOutcomesOtherThanAdoptedChangeNothing(t *testing.T) {
	for _, outcome := range []string{importer.AdoptWould, importer.AdoptOccupied, importer.AdoptStateChanged, importer.AdoptKindInactive, importer.AdoptFailed} {
		f := newFixture(t)
		p := f.file(f.movies, "Dockside.2026.mkv")
		f.scan()
		f.adopter.res = importer.AdoptResult{Outcome: outcome, Current: []string{"/m/cur.mkv"}}
		res, err := f.svc.Adopt(t.Context(), []AdoptEntry{{ID: f.entry(p).ID}}, false, "user")
		if err != nil || res[0].Outcome != outcome || res[0].Current[0] != "/m/cur.mkv" || res[0].ID != f.entry(p).ID {
			t.Errorf("%s: %+v %v", outcome, res, err)
		}
		if len(f.entries()) != 1 || len(f.bus.Of(domain.EvUnmappedAdopted)) != 0 {
			t.Errorf("%s: the entry stays and nothing is announced", outcome)
		}
	}
}

func TestAdoptRefusesWhatCannotBeAdopted(t *testing.T) {
	f := newFixture(t)
	none := f.file(f.movies, "Unknown.mkv")
	resized := f.file(f.movies, "Dockside.2026.mkv")
	gone := f.file(f.movies, "Dockside (2026)/Dockside.mkv")
	f.scan()
	if err := os.WriteFile(resized, []byte("other size"), 0o644); err != nil {
		t.Fatal(err)
	}
	goneID := f.entry(gone).ID
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Adopt(t.Context(), []AdoptEntry{{ID: f.entry(none).ID}, {ID: f.entry(resized).ID}, {ID: goneID}, {ID: 999}}, false, "user")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{NoSuggestion, importer.AdoptStateChanged, importer.AdoptStateChanged, importer.AdoptStateChanged}
	for i, r := range res {
		if r.Outcome != want[i] || r.Message == "" {
			t.Errorf("%d: %+v", i, r)
		}
	}
	if len(f.adopter.reqs) != 0 {
		t.Error("nothing reached the importer")
	}
}

func TestAdoptInAnUnreachableRootTouchesNothing(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	f.svc.d.Probe = func(string) error { return errors.New("not mounted") }
	res, _ := f.svc.Adopt(t.Context(), []AdoptEntry{{ID: f.entry(p).ID}}, false, "user")
	if res[0].Outcome != importer.AdoptStateChanged || len(f.adopter.reqs) != 0 {
		t.Errorf("%+v", res)
	}
}

func TestAdoptTakesOneToAHundredEntries(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Adopt(t.Context(), nil, false, "user"); !errors.Is(err, ErrBatch) {
		t.Errorf("empty: %v", err)
	}
	many := make([]AdoptEntry, MaxBatch+1)
	if _, err := f.svc.Adopt(t.Context(), many, false, "user"); !errors.Is(err, ErrBatch) {
		t.Errorf("too many: %v", err)
	}
	if res, err := f.svc.Adopt(t.Context(), many[:MaxBatch], false, "user"); err != nil || len(res) != MaxBatch {
		t.Errorf("a full batch: %d %v", len(res), err)
	}
}
