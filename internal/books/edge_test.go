// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestMergeAnnouncesTheTargetAndKeepsTheAlias(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	us := f.unitsByTitle(t, a.ID)
	omnibus, salt := us["The Glass Rivers Omnibus/ebook"].WorkID, us["Salt Engines/ebook"].WorkID
	if _, err := f.svc.Merge(ctx, omnibus, salt); err != nil {
		t.Fatal(err)
	}
	evs := f.pub.of(domain.EvItemUpdated)
	last := evs[len(evs)-1]
	if d := last.Data.(domain.ItemEventData); d.Reason != "merged" || len(last.Items) != 1 || last.Items[0].Ref.Variant != "work" || last.Items[0].Ref.ID != salt {
		t.Fatalf("%+v", last)
	}
	// the source stays as an alias, so a refresh does not bring it back
	if _, err := f.svc.RefreshAuthor(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.Stop()
	d, _ := f.svc.Detail(ctx, a.ID)
	for _, w := range d.Works {
		if w.ID == omnibus || w.Title == "The Glass Rivers Omnibus" {
			t.Fatalf("the merged work came back: %+v", d.Works)
		}
	}
}

func TestLocalAudiobookEditionKeepsNarratorAndLength(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{Formats: []string{"audiobook"}})
	w := f.unitsByTitle(t, a.ID)["Glass Rivers/audiobook"].WorkID
	e, err := f.svc.AddEdition(ctx, w, EditionInput{Format: "audiobook", Narrator: "Rae Moss", DurationSec: 36000, Language: "eng"})
	if err != nil || !e.Local || e.Narrator != "Rae Moss" || e.DurationSec != 36000 {
		t.Fatalf("%+v %v", e, err)
	}
	lw, err := f.svc.AddLocalWork(ctx, a.ID, LocalWork{Title: "Night Ferries", FirstYear: 2020, Series: "Harbour", SeriesPosition: "3", Formats: []string{"ebook"}})
	if err != nil || !lw.Local || lw.Series != "Harbour" || lw.SeriesPosition != "3" {
		t.Fatalf("%+v %v", lw, err)
	}
}

func TestProviderDownReadsTheDatabase(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	w := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"].WorkID
	if _, err := f.svc.Work(ctx, w); err != nil {
		t.Fatal(err)
	}
	f.meta.set(func(m *fakeMeta) { m.err = errors.New("provider down"); m.calls = 0 })
	if rows, _, err := f.svc.List(ctx, 0, 10); err != nil || len(rows) != 1 {
		t.Fatalf("list: %v", err)
	}
	if d, err := f.svc.Detail(ctx, a.ID); err != nil || len(d.Works) == 0 {
		t.Fatalf("detail: %v", err)
	}
	if wd, err := f.svc.Work(ctx, w); err != nil || wd.Stale || len(wd.Editions) == 0 {
		t.Fatalf("fresh editions are read from the database: %+v %v", wd, err)
	}
	f.advance(40 * 24 * time.Hour)
	if wd, err := f.svc.Work(ctx, w); err != nil || !wd.Stale || len(wd.Editions) == 0 {
		t.Fatalf("old editions are kept and marked stale: %+v %v", wd, err)
	}
	if f.meta.calls != 0 {
		t.Fatalf("no author call while reading: %d", f.meta.calls)
	}
}

func TestItemNamesAuthorsWorksAndUnits(t *testing.T) {
	f := newFixture(t)
	a := f.add(t, AddAuthorRequest{})
	u := f.unitsByTitle(t, a.ID)["Glass Rivers/ebook"]
	cases := []struct {
		ref  domain.ItemRef
		want string
	}{
		{a.Ref(), "Ada Quill"},
		{domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantWork, ID: u.WorkID}, "Ada Quill - Glass Rivers"},
		{u.Ref(), "Ada Quill - Glass Rivers (ebook)"},
		{domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantAuthor, ID: 999}, ""},
		{domain.ItemRef{Kind: domain.KindBook, Variant: domain.VariantWork, ID: 999}, ""},
		{domain.ItemRef{Kind: domain.KindBook, Variant: "ebook", ID: 999}, ""},
	}
	for _, c := range cases {
		if got := f.svc.Item(ctx, c.ref); got.Title != c.want || got.Ref != c.ref {
			t.Errorf("%+v: %+v, want %q", c.ref, got, c.want)
		}
	}
}
